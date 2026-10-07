// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

// job is a file that needs reading.
type job struct {
	rel     string
	path    string
	existed bool
}

// outcome is the result of reading one file.
type outcome struct {
	err     error
	track   Track
	existed bool
}

// walker visits the files of one folder and queues the ones that changed.
type walker struct {
	known map[string]stamp
	// playable reports whether a file name is one the scanner reads.
	playable   func(name string) bool
	seen       map[string]bool
	jobs       chan<- job
	root       string
	errors     []error
	unchanged  int
	incomplete bool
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

// Scan indexes every folder in roots. Unchanged files are skipped. Tracks under a folder that
// was fully scanned but no longer has the file are removed, and so are tracks under folders
// that are no longer in roots.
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

// collect writes read tracks in batches and counts the outcomes.
func (s *Scanner) collect(ctx context.Context, outcomes <-chan outcome, res *Result) error {
	batch := make([]Track, 0, batchSize)

	var writeErr error

	flush := func() {
		if len(batch) > 0 && writeErr == nil {
			writeErr = s.upsert(ctx, batch)
		}

		batch = batch[:0]
	}

	for out := range outcomes {
		switch {
		case out.err != nil:
			res.Failed++

			res.Errors = appendCapped(res.Errors, out.err)
		case out.existed:
			res.Updated++

			batch = append(batch, out.track)
		default:
			res.Added++

			batch = append(batch, out.track)
		}

		if len(batch) == batchSize {
			flush()
		}
	}

	flush()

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

// work reads queued files.
func (s *Scanner) work(ctx context.Context, dir *os.Root, root string, jobs <-chan job, outcomes chan<- outcome) {
	for queued := range jobs {
		track, err := readFile(ctx, dir, queued, s.ffmpeg)

		track.Root = root

		select {
		case outcomes <- outcome{track: track, err: err, existed: queued.existed}:
		case <-ctx.Done():
			return
		}
	}
}

// newWalker returns a walker for the folder root that queues files changed since known.
//
// Parameters:
//   - root: the folder being walked.
//   - known: the stored version of every track under root.
//   - jobs: where changed files are queued.
//
// Returns:
//   - *walker: a walker that has seen nothing yet.
func newWalker(
	root string, known map[string]stamp, jobs chan<- job, playable func(name string) bool,
) *walker {
	return &walker{
		known:      known,
		playable:   playable,
		seen:       make(map[string]bool),
		jobs:       jobs,
		root:       root,
		errors:     nil,
		unchanged:  0,
		incomplete: false,
	}
}

// queue sends a regular file to the workers when it changed since the last scan.
func (w *walker) queue(ctx context.Context, dir *os.Root, rel string) error {
	// Stat follows symlinks that stay inside the folder.
	info, err := dir.Stat(rel)
	if err != nil {
		w.errors = append(w.errors, err)

		return nil
	}

	if !info.Mode().IsRegular() {
		return nil
	}

	path := filepath.Join(w.root, filepath.FromSlash(rel))

	w.seen[path] = true

	old, existed := w.known[path]
	if existed && old == (stamp{size: info.Size(), mtime: info.ModTime().UnixNano()}) {
		w.unchanged++

		return nil
	}

	select {
	case w.jobs <- job{rel: rel, path: path, existed: existed}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("walk: %w", ctx.Err())
	}
}

// visit handles one walk entry.
func (w *walker) visit(ctx context.Context, dir *os.Root, rel string, entry fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		return w.walkFailed(rel, walkErr)
	}

	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("walk: %w", err)
	}

	stop, result := skip(rel, entry, w.playable)
	if stop {
		return result
	}

	return w.queue(ctx, dir, rel)
}

// walkFailed handles an entry the walk could not read.
//
// Returns:
//   - error: walkErr for the folder itself, or nil so the walk goes on past a subfolder.
func (w *walker) walkFailed(rel string, walkErr error) error {
	if rel == "." {
		return walkErr
	}

	// An unreadable subfolder hides files, so the folder must not be pruned.
	w.errors = append(w.errors, walkErr)
	w.incomplete = true

	return nil
}

// skip reports whether the walk passes over entry instead of reading it. Hidden entries,
// folders, and files without a known audio codec are skipped.
//
// Returns:
//   - bool: true when entry is not read.
//   - error: [fs.SkipDir] for a hidden folder, otherwise nil.
func skip(rel string, entry fs.DirEntry, playable func(name string) bool) (bool, error) {
	hidden := rel != "." && strings.HasPrefix(entry.Name(), ".")

	switch {
	case entry.IsDir() && hidden:
		return true, fs.SkipDir
	case entry.IsDir(), hidden, !playable(entry.Name()):
		return true, nil
	default:
		return false, nil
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
