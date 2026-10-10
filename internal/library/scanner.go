// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Result summarizes a scan.
type Result struct {
	// Errors holds the first per-file errors.
	Errors []error
	// Missing lists folders that could not be opened. Their tracks are kept, so an unmounted
	// drive does not empty the library.
	Missing   []string
	Added     int
	Updated   int
	Removed   int
	Unchanged int
	Failed    int
}

// Scanner indexes music folders into the store.
type Scanner struct {
	db *store.Store
	// ffmpeg reads the formats only it decodes, or nil to skip those files.
	ffmpeg  *audio.FFmpeg
	workers int
}

// stamp identifies a file version without reading it.
type stamp struct {
	size  int64
	mtime int64
}

// indexed is what the index holds about a file before a scan reads it.
type indexed struct {
	// version is the file version the index holds the tags of.
	version stamp
	// probed reports whether the file's stream header was read, recognized or not.
	probed bool
}

// job is a file that needs reading.
type job struct {
	// rel is the file's path inside the folder being scanned, with forward slashes.
	rel string
	// path is the file's full path, which the index holds it under.
	path string
	// existed reports whether the index already holds the file.
	existed bool
	// headerOnly means the file is unchanged and only its stream header needs reading.
	headerOnly bool
}

// outcome is the result of reading one file.
type outcome struct {
	// err is the read failure, or nil.
	err error
	// track is what was read.
	track Track
	// existed reports whether the index already held the file.
	existed bool
	// headerOnly means track holds only the file's path and format.
	headerOnly bool
}

const (
	// maxWorkers bounds concurrent file reads. Scans are I/O bound, so more rarely helps.
	maxWorkers = 8
	// batchSize is how many tracks are written per transaction.
	batchSize = 200
	// maxErrors is how many per-file errors a result keeps.
	maxErrors = 20
)

// NewScanner returns a scanner writing to db.
func NewScanner(db *store.Store) *Scanner {
	return &Scanner{db: db, ffmpeg: nil, workers: min(runtime.NumCPU(), maxWorkers)}
}

// Scan indexes every folder in roots. Unchanged files are skipped, apart from reading the stream
// header of an unchanged file once when the index has never recorded its format. Tracks under a
// folder that was fully scanned but no longer has the file are removed, and so are tracks under
// folders that are no longer in roots.
func (s *Scanner) Scan(ctx context.Context, roots []string) (Result, error) {
	var res Result

	for _, root := range roots {
		err := s.scanRoot(ctx, root, &res)
		if err != nil {
			return res, err
		}
	}

	removed, err := s.dropOtherRoots(ctx, roots)
	if err != nil {
		return res, err
	}

	res.Removed += removed

	return res, nil
}

// UseFFmpeg lets the scanner index the formats only ffmpeg decodes, such as M4A and Opus.
// Without it, those files are skipped.
func (s *Scanner) UseFFmpeg(ff *audio.FFmpeg) {
	s.ffmpeg = ff
}

// collect writes read tracks and probed formats in batches and counts the outcomes. A file
// whose header alone was read counts as unchanged.
//
// Parameters:
//   - ctx: bounds the writes.
//   - outcomes: the read files, until the channel closes.
//   - res: the result the counts and errors are added to.
//
// Returns:
//   - error: the first write failure. Later batches are not written after one.
func (s *Scanner) collect(ctx context.Context, outcomes <-chan outcome, res *Result) error {
	tracks := make([]Track, 0, batchSize)
	formats := make([]Track, 0, batchSize)

	var writeErr error

	// flush saves batch with save, unless an earlier write failed, and empties it.
	flush := func(batch []Track, save func(context.Context, []Track) error) []Track {
		if len(batch) > 0 && writeErr == nil {
			writeErr = save(ctx, batch)
		}

		return batch[:0]
	}

	for out := range outcomes {
		switch {
		case out.err != nil:
			res.Failed++

			res.Errors = appendCapped(res.Errors, out.err)
		case out.headerOnly:
			res.Unchanged++

			formats = append(formats, out.track)
		case out.existed:
			res.Updated++

			tracks = append(tracks, out.track)
		default:
			res.Added++

			tracks = append(tracks, out.track)
		}

		if len(tracks) == batchSize {
			tracks = flush(tracks, s.upsert)
		}

		if len(formats) == batchSize {
			formats = flush(formats, s.saveFormats)
		}
	}

	flush(tracks, s.upsert)
	flush(formats, s.saveFormats)

	return writeErr
}

// playable reports whether the scanner can read a file, judged by its name.
func (s *Scanner) playable(name string) bool {
	switch audio.CodecForName(name) {
	case audio.CodecUnknown:
		return false
	case audio.CodecFFmpeg:
		return s.ffmpeg != nil
	default:
		return true
	}
}

// scanRoot indexes one folder.
func (s *Scanner) scanRoot(ctx context.Context, root string, res *Result) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		res.Missing = append(res.Missing, root)

		return nil
	}

	defer dir.Close()

	known, err := s.known(ctx, root)
	if err != nil {
		return err
	}

	jobs := make(chan job)
	outcomes := make(chan outcome)

	var workers, writer sync.WaitGroup

	for range s.workers {
		workers.Go(func() { s.work(ctx, dir, root, jobs, outcomes) })
	}

	var writeErr error

	writer.Go(func() { writeErr = s.collect(ctx, outcomes, res) })

	walk := newWalker(root, known, jobs, s.playable)
	walkErr := fs.WalkDir(dir.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		return walk.visit(ctx, dir, rel, entry, err)
	})

	close(jobs)
	workers.Wait()
	close(outcomes)
	writer.Wait()

	res.Unchanged += walk.unchanged

	res.Errors = appendCapped(res.Errors, walk.errors...)

	res.Failed += len(walk.errors)

	err = errors.Join(walkErr, writeErr)
	if err != nil {
		return fmt.Errorf("scan %s: %w", root, err)
	}

	if walk.incomplete {
		return nil
	}

	removed, err := s.prune(ctx, known, walk.seen)

	res.Removed += removed

	return err
}

// work reads queued files: whole, or only the header of a file that needs only its format.
//
// Parameters:
//   - ctx: bounds the reads, and stops the worker when it is done.
//   - dir: the folder being scanned.
//   - root: the folder's path, which each read track records.
//   - jobs: the queued files, until the channel closes.
//   - outcomes: where each read is sent.
func (s *Scanner) work(ctx context.Context, dir *os.Root, root string, jobs <-chan job, outcomes chan<- outcome) {
	for queued := range jobs {
		var (
			track Track
			err   error
		)

		if queued.headerOnly {
			track, err = probeFile(ctx, dir, queued)
		} else {
			track, err = readFile(ctx, dir, queued, s.ffmpeg)
		}

		track.Root = root

		select {
		case outcomes <- outcome{track: track, err: err, existed: queued.existed, headerOnly: queued.headerOnly}:
		case <-ctx.Done():
			return
		}
	}
}

// readFile opens and reads one queued file.
func readFile(ctx context.Context, dir *os.Root, queued job, ff *audio.FFmpeg) (Track, error) {
	file, err := dir.Open(queued.rel)
	if err != nil {
		return Track{}, readError(queued.path, err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return Track{}, readError(queued.path, err)
	}

	return readTrack(ctx, file, queued.path, info, ff)
}

// probeFile reads only the stream header of one queued file, for a file the index holds the
// tags of but not the format.
//
// Parameters:
//   - ctx: checked before the header is read.
//   - dir: the folder being scanned.
//   - queued: the file.
//
// Returns:
//   - Track: the track's path and format, with the other fields unset.
//   - error: the open or read failure, or ctx's error. A header the probe does not recognize
//     is not an error, so the file is recorded as probed with no format.
func probeFile(ctx context.Context, dir *os.Root, queued job) (Track, error) {
	file, err := dir.Open(queued.rel)
	if err != nil {
		return Track{}, readError(queued.path, err)
	}

	defer file.Close()

	format, err := probe(ctx, file)
	if err != nil {
		return Track{}, readError(queued.path, err)
	}

	var track Track

	track.Path = queued.path
	track.StreamCodec = format.Codec
	track.BitDepth = format.BitDepth
	track.SampleRate = format.SampleRate

	return track, nil
}

// appendCapped appends errs to list, keeping at most maxErrors.
func appendCapped(list []error, errs ...error) []error {
	for _, err := range errs {
		if len(list) == maxErrors {
			break
		}

		list = append(list, err)
	}

	return list
}
