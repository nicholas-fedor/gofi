// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Result summarizes a scan.
type Result struct {
	// Errors holds the first per-file errors.
	Errors []error
	// Missing lists folders that could not be opened, and folders that hold nothing at all while
	// the index holds tracks under them, as the empty mount point of a share that is not mounted
	// does, and folders where a file's read stalled, as on a share that stopped answering. Their
	// tracks are kept, so an unmounted drive does not empty the library.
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
	ffmpeg *ffmpeg.Decoder
	// progress receives how many audio files a scan has come to, or is nil.
	progress func(found int)
	// reader reads one queued file, [Scanner.read] outside tests.
	reader func(ctx context.Context, dir *os.Root, queued job) (local.Track, error)
	// fileDeadline is how long a scan waits for one file before it takes the file's share for
	// stuck.
	fileDeadline time.Duration
	workers      int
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
	// gainRead reports whether the file's loudness tags were read, set or not.
	gainRead bool
}

// refresh lists what a scan reads of an unchanged file, whose index entry predates the columns
// that record it. Nothing listed means the file is read whole.
type refresh struct {
	// header means the file's stream header is read, for its format.
	header bool
	// gain means the file's loudness tags are read, for its gain data.
	gain bool
}

// job is a file that needs reading.
type job struct {
	// rel is the file's path inside the folder being scanned, with forward slashes.
	rel string
	// path is the file's full path, which the index holds it under.
	path string
	// refresh lists what is read of an unchanged file, or nothing to read the file whole.
	refresh refresh
	// existed reports whether the index already holds the file.
	existed bool
}

// outcome is the result of reading one file.
type outcome struct {
	// err is the read failure, or nil.
	err error
	// track is what was read.
	track local.Track
	// refresh lists what track holds besides its path, for an unchanged file, or nothing for
	// a file read whole.
	refresh refresh
	// existed reports whether the index already held the file.
	existed bool
}

const (
	// maxWorkers bounds concurrent file reads. Scans are I/O bound, so more rarely helps.
	maxWorkers = 8
	// batchSize is how many tracks are written per transaction.
	batchSize = 200
	// maxErrors is how many per-file errors a result keeps.
	maxErrors = 20
)

// errPanic is the failure of a file whose reading panicked.
var errPanic = errors.New("reading the file panicked")

// NewScanner returns a scanner writing to db.
func NewScanner(db *store.Store) *Scanner {
	scanner := &Scanner{
		db: db, ffmpeg: nil, progress: nil, reader: nil, fileDeadline: defaultFileDeadline,
		workers: min(runtime.NumCPU(), maxWorkers),
	}

	scanner.reader = scanner.read

	return scanner
}

// Scan indexes every folder in roots. Unchanged files are skipped, apart from reading the stream
// header of an unchanged file once when the index has never recorded its format, and its
// loudness tags once when the index has never recorded its gain data. Tracks under a
// folder that was fully scanned but no longer has the file are removed, and so are tracks under
// folders that are no longer in roots.
func (s *Scanner) Scan(ctx context.Context, roots []string) (Result, error) {
	var res Result

	found := s.counter()

	for _, root := range roots {
		err := s.scanRoot(ctx, root, &res, found)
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
func (s *Scanner) UseFFmpeg(ff *ffmpeg.Decoder) {
	s.ffmpeg = ff
}

// collect writes read tracks and refreshed files in batches and counts the outcomes. A file
// whose header or loudness tags alone were read counts as unchanged.
//
// Parameters:
//   - ctx: bounds the writes.
//   - outcomes: the read files, until the channel closes.
//   - res: the result the counts and errors are added to.
//
// Returns:
//   - error: the first write failure. Later batches are not written after one.
func (s *Scanner) collect(ctx context.Context, outcomes <-chan outcome, res *Result) error {
	tracks := make([]local.Track, 0, batchSize)
	refreshed := make([]outcome, 0, batchSize)

	var writeErr error

	for out := range outcomes {
		switch {
		case out.err != nil:
			res.Failed++

			res.Errors = appendCapped(res.Errors, out.err)
		case out.refresh != (refresh{}):
			res.Unchanged++

			refreshed = append(refreshed, out)
		case out.existed:
			res.Updated++

			tracks = append(tracks, out.track)
		default:
			res.Added++

			tracks = append(tracks, out.track)
		}

		if len(tracks) == batchSize {
			tracks, writeErr = flush(ctx, tracks, s.upsert, writeErr)
		}

		if len(refreshed) == batchSize {
			refreshed, writeErr = flush(ctx, refreshed, s.saveRefreshed, writeErr)
		}
	}

	_, writeErr = flush(ctx, tracks, s.upsert, writeErr)
	_, writeErr = flush(ctx, refreshed, s.saveRefreshed, writeErr)

	return writeErr
}

// playable reports whether the scanner can read a file, judged by its name.
func (s *Scanner) playable(name string) bool {
	codec := codecs.ForName(name)

	switch {
	case codec == media.CodecUnknown:
		return false
	case !decode.Native(codec):
		return s.ffmpeg != nil
	default:
		return true
	}
}

// read reads one queued file, or what the index lacks of it. A panic in a tag or stream parser
// that a malformed file trips becomes the file's failure, so one file cannot stop gofi.
//
//nolint:nonamedreturns // The deferred recover sets the results.
func (s *Scanner) read(ctx context.Context, dir *os.Root, queued job) (track local.Track, err error) {
	defer func() {
		if r := recover(); r != nil {
			track, err = local.Track{}, readError(queued.path, fmt.Errorf("%w: %v", errPanic, r))
		}
	}()

	if queued.refresh != (refresh{}) {
		return refreshFile(ctx, dir, queued)
	}

	return readFile(ctx, dir, queued, s.ffmpeg)
}

// scanRoot indexes one folder, calling found for each audio file its walk comes to. A folder
// that cannot be opened, or that holds nothing while the index holds tracks under it, is listed
// as missing, and its tracks are kept.
//
// Parameters:
//   - ctx: stops the scan.
//   - root: the folder.
//   - res: the result the counts and errors are added to.
//   - found: is called for each audio file the walk comes to.
//
// Returns:
//   - error: the index read, walk or write failure.
func (s *Scanner) scanRoot(ctx context.Context, root string, res *Result, found func()) error {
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

	if emptied(dir, known) {
		res.Missing = append(res.Missing, root)

		return nil
	}

	return s.scanTree(ctx, &tree{dir: dir, known: known, root: root, start: "."}, res, found)
}

// work reads queued files: whole, or only what an unchanged file needs, its header or its
// loudness tags. A read that stalls goes to stalled, and the worker stops.
//
// Parameters:
//   - ctx: bounds the reads, and stops the worker when it is done.
//   - dir: the folder being scanned.
//   - root: the folder's path, which each read track records.
//   - jobs: the queued files, until the channel closes.
//   - outcomes: where each read is sent.
//   - stalled: takes the failure of a read that stalled.
func (s *Scanner) work(
	ctx context.Context, dir *os.Root, root string, jobs <-chan job, outcomes chan<- outcome, stalled func(error),
) {
	for queued := range jobs {
		track, err := s.readWithin(ctx, dir, queued)
		if errors.Is(err, ErrStalled) {
			stalled(err)

			return
		}

		if ctx.Err() != nil {
			return
		}

		track.Root = root

		select {
		case outcomes <- outcome{track: track, err: err, existed: queued.existed, refresh: queued.refresh}:
		case <-ctx.Done():
			return
		}
	}
}

// readFile opens and reads one queued file.
func readFile(ctx context.Context, dir *os.Root, queued job, ff *ffmpeg.Decoder) (local.Track, error) {
	file, err := local.OpenRegularIn(dir, queued.rel)
	if err != nil {
		return local.Track{}, readError(queued.path, err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return local.Track{}, readError(queued.path, err)
	}

	return readTrack(ctx, file, queued.path, info, ff)
}

// refreshFile reads what the index lacks of one unchanged queued file: its stream header, for a
// file the index holds the tags of but not the format, and its loudness tags, for a file the
// index holds the tags of but not the gain data.
//
// Parameters:
//   - ctx: checked before the header is read.
//   - dir: the folder being scanned.
//   - queued: the file, with what to read of it.
//
// Returns:
//   - Track: the track's path, and its format or gain data as queued asks, with the other
//     fields unset.
//   - error: the open or read failure, or ctx's error. A header the probe does not recognize
//     is not an error, so the file is recorded as probed with no format, and neither are tags
//     that do not parse, so the file is recorded with no gain data.
func refreshFile(ctx context.Context, dir *os.Root, queued job) (local.Track, error) {
	file, err := local.OpenRegularIn(dir, queued.rel)
	if err != nil {
		return local.Track{}, readError(queued.path, err)
	}

	defer file.Close()

	var track local.Track

	track.Path = queued.path

	if queued.refresh.header {
		format, probeErr := probe(ctx, file)
		if probeErr != nil {
			return local.Track{}, readError(queued.path, probeErr)
		}

		track.StreamCodec = format.Codec
		track.BitDepth = format.BitDepth
		track.SampleRate = format.SampleRate
	}

	if queued.refresh.gain {
		meta, tagErr := local.ReadTags(file)
		if tagErr == nil {
			track.Gain = readGain(meta)
		}
	}

	return track, nil
}

// flush saves batch with save, unless an earlier write failed, and returns it emptied.
//
// Parameters:
//   - ctx: bounds the write.
//   - batch: the batch to save.
//   - save: writes the batch.
//   - failed: the first write failure so far, or nil.
//
// Returns:
//   - []T: batch with its length at 0, to fill again.
//   - error: the first write failure, failed or else the save's.
func flush[T any](ctx context.Context, batch []T, save func(context.Context, []T) error, failed error) ([]T, error) {
	if len(batch) > 0 && failed == nil {
		failed = save(ctx, batch)
	}

	return batch[:0], failed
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
