// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Scanner records the files of the music folders in the store.
type Scanner struct {
	db *store.Store
	// ffmpeg reads the formats only it decodes, or nil to skip those files.
	ffmpeg *ffmpeg.Decoder
	// progress receives how many audio files a scan has come to, or is nil.
	progress func(found int)
	// reader reads one queued file, or what the index lacks of it. Outside tests it is the
	// scanner's own reader, which turns a parser's panic into the file's failure.
	reader func(ctx context.Context, dir *os.Root, queued job) (local.Track, error)
	// articles returns the articles names sort without, read as each write starts.
	articles func() catalog.Articles
	// fileDeadline is how long a scan waits for one file before it takes the file's share for
	// stuck.
	fileDeadline time.Duration
	workers      int
}

// stamp is the size and change time of a file, which identify its version without a read of it.
type stamp struct {
	size  int64
	mtime int64
}

// indexed is what the index records about a file before a scan reads it.
type indexed struct {
	// version is the file version whose tags are in the index.
	version stamp
	// probed reports whether the file's stream header was read, recognized or not.
	probed bool
	// tagsRead reports whether every tag gofi keeps was read, set or not.
	tagsRead bool
}

// refresh lists what a scan reads of an unchanged file, whose index entry lacks it or predates how gofi
// reads it. A refresh with both fields false means the file is read whole.
type refresh struct {
	// header means the file's stream header is read, for its format.
	header bool
	// tags means the file's tags are read.
	tags bool
}

// job is a file that needs reading.
type job struct {
	// rel is the file's path inside the folder being scanned, with forward slashes.
	rel string
	// path is the file's full path, which the index stores it under.
	path string
	// refresh lists what is read of an unchanged file, or nothing to read the file whole.
	refresh refresh
	// existed reports whether the file is already in the index.
	existed bool
}

// outcome is the result of reading one file.
type outcome struct {
	// err is the read failure, or nil.
	err error
	// track is what was read.
	track local.Track
	// refresh lists what track holds besides its path, for an unchanged file, or nothing for a file
	// read whole.
	refresh refresh
	// existed reports whether the file was already in the index.
	existed bool
}

const (
	// maxWorkers bounds concurrent file reads. Scans are I/O bound, and more workers add little.
	maxWorkers = 8
	// batchSize is how many tracks are written per transaction.
	batchSize = 200
	// maxErrors is how many per-file errors a result keeps.
	maxErrors = 20
)

// errPanic is the failure of a file whose reading panicked.
var errPanic = errors.New("reading the file panicked")

// New returns a scanner writing to db.
//
// Parameters:
//   - db: the database.
//
// Returns:
//   - *Scanner: the scanner.
func New(db *store.Store) *Scanner {
	scanner := &Scanner{
		db: db, ffmpeg: nil, progress: nil, reader: nil, articles: catalog.DefaultArticles,
		fileDeadline: defaultFileDeadline,
		workers:      min(runtime.NumCPU(), maxWorkers),
	}

	scanner.reader = scanner.read

	return scanner
}

// Scan indexes every folder in roots.
//
// Unchanged files are skipped. The scan still reads an unchanged file's stream header once when the
// index has never recorded its format. It reads the file's tags once when the index does not have all
// that gofi reads of them.
//
// Tracks whose file is gone from a folder that was fully scanned are removed. Tracks under folders
// that are not among the roots are removed too.
//
// Parameters:
//   - ctx: ends the scan.
//   - roots: the music folders.
//
// Returns:
//   - source.ScanResult: what the scan added, updated, and removed, and the files it could not
//     read. It holds what was done so far when the scan fails.
//   - error: the failure that ended the scan, such as ctx's end or a failed write.
func (s *Scanner) Scan(ctx context.Context, roots []string) (source.ScanResult, error) {
	var res source.ScanResult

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

// UseArticles has the scanner key names by the articles in force when each write starts, in place
// of the default list.
//
// Parameters:
//   - articles: returns the articles names sort without.
func (s *Scanner) UseArticles(articles func() catalog.Articles) {
	s.articles = articles
}

// UseFFmpeg lets the scanner index the formats only ffmpeg decodes, such as M4A and Opus, which are
// skipped without it.
//
// Parameters:
//   - ff: the installed ffmpeg.
func (s *Scanner) UseFFmpeg(ff *ffmpeg.Decoder) {
	s.ffmpeg = ff
}

// collect writes read tracks and refreshed files in batches and counts the outcomes. A file
// whose header alone was read counts as unchanged. One whose tags were read again counts as updated.
//
// Parameters:
//   - ctx: bounds the writes.
//   - outcomes: the read files, until the channel closes.
//   - res: the result the counts and errors are added to.
//
// Returns:
//   - error: the first write failure, after which no batch is written.
func (s *Scanner) collect(ctx context.Context, outcomes <-chan outcome, res *source.ScanResult) error {
	tracks := make([]local.Track, 0, batchSize)
	refreshed := make([]outcome, 0, batchSize)

	var writeErr error

	for out := range outcomes {
		switch {
		case out.err != nil:
			res.Failed++

			res.Errors = appendCapped(res.Errors, out.err)
		case out.refresh != (refresh{}):
			if out.refresh.tags {
				res.Updated++
			} else {
				res.Unchanged++
			}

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
//
// Parameters:
//   - name: the file's name.
//
// Returns:
//   - bool: whether the scanner can read it.
func (s *Scanner) playable(name string) bool {
	codec := audio.CodecForName(name)

	switch {
	case codec == audio.CodecUnknown:
		return false
	case !decode.Native(codec):
		return s.ffmpeg != nil
	default:
		return true
	}
}

// read reads one queued file, or what the index lacks of it. A panic in a tag or stream parser that
// a malformed file trips becomes the file's failure, so one file cannot stop gofi.
//
// Parameters:
//   - ctx: bounds the read.
//   - dir: the music folder.
//   - queued: the file, and what to refresh of a file the index already has.
//
// Returns:
//   - track: the track, with no root yet.
//   - err: why the file cannot be read.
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

// scanRoot indexes one folder. It calls found for each audio file its walk comes to. A folder that
// cannot be opened, or that is empty while the index has tracks under it, is listed as missing, and
// its tracks are kept.
//
// Parameters:
//   - ctx: stops the scan.
//   - root: the folder.
//   - res: the result the counts and errors are added to.
//   - found: is called for each audio file the walk comes to.
//
// Returns:
//   - error: the index read, walk, or write failure.
func (s *Scanner) scanRoot(ctx context.Context, root string, res *source.ScanResult, found func()) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		res.Missing = append(res.Missing, root)

		return nil
	}

	defer dir.Close()

	at := &tree{dir: dir, index: s.entriesUnder(root, "."), root: root, start: "."}

	gone, err := at.emptied(ctx)
	if err != nil {
		return err
	}

	if gone {
		res.Missing = append(res.Missing, root)

		return nil
	}

	return s.scanTree(ctx, at, res, found)
}

// work reads queued files. It reads a file whole, or only the header or the tags an
// unchanged file needs. A read that stalls goes to stalled, and the worker stops.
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
		if errors.Is(err, errStalled) {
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

// appendCapped appends errs to list, keeping at most 20.
//
// Parameters:
//   - list: the failures so far.
//   - errs: the failures to append.
//
// Returns:
//   - []error: the list.
func appendCapped(list []error, errs ...error) []error {
	for _, err := range errs {
		if len(list) == maxErrors {
			break
		}

		list = append(list, err)
	}

	return list
}
