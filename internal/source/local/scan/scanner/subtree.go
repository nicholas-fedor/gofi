// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// tree is the part of a music folder one walk covers: the whole folder, or a folder or file
// inside it.
type tree struct {
	// dir is the music folder, opened.
	dir *os.Root
	// known is the index's entry for every track under start, by path.
	known map[string]indexed
	// root is the music folder's path, which the index holds its tracks under.
	root string
	// start is where the walk starts, inside root, with forward slashes: "." for root itself.
	start string
}

// ScanDirs indexes the folders and files paths names inside the music folder root, such as the
// ones a watch of the folder saw change. It follows the rules of [Scanner.Scan]. Unchanged files
// are skipped, and so are hidden files and folders and files no decoder reads. Tracks under a
// path that was walked whole but does not hold them now are removed. So is every track under a
// path that is gone. Tracks of other music folders are left as they are. A path that is root
// itself scans the whole folder. A path inside another, outside root or under a hidden name is
// left out. A music folder that cannot be opened is listed as missing. So is one scanned whole
// that holds nothing while the index holds tracks under it. Their tracks are kept.
//
// Parameters:
//   - ctx: stops the scan.
//   - root: the music folder, as the local.paths setting holds it.
//   - paths: the absolute paths of the folders and files to scan.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: the cancellation of ctx, or the index read, walk or write failure.
func (s *Scanner) ScanDirs(ctx context.Context, root string, paths []string) (source.ScanResult, error) {
	var res source.ScanResult

	starts := subtrees(root, paths)
	if len(starts) == 0 {
		return res, nil
	}

	dir, err := os.OpenRoot(root)
	if err != nil {
		res.Missing = append(res.Missing, root)

		return res, nil
	}

	defer dir.Close()

	found := s.counter()

	for _, start := range starts {
		known, err := s.knownUnder(ctx, root, start)
		if err != nil {
			return res, err
		}

		if start == "." && emptied(dir, known) {
			res.Missing = append(res.Missing, root)

			continue
		}

		err = s.scanTree(ctx, &tree{dir: dir, known: known, root: root, start: start}, &res, found)
		if err != nil {
			return res, err
		}
	}

	return res, nil
}

// knownUnder returns the index's entry for every track under start inside root, as known does
// for the whole folder. That is the track at start itself and every track whose path starts
// with start and a separator. So a folder named Music2 is not taken for one inside Music.
//
// Parameters:
//   - ctx: bounds the query.
//   - root: the music folder.
//   - start: the folder or file inside root, with forward slashes, or "." for root itself.
//
// Returns:
//   - map[string]indexed: the index's entry for each track, by path.
//   - error: the query failure.
func (s *Scanner) knownUnder(ctx context.Context, root, start string) (map[string]indexed, error) {
	if start == "." {
		return s.known(ctx, root)
	}

	at := filepath.Join(root, filepath.FromSlash(start))

	// Paths stored as blobs compare byte by byte, so the paths under at sort from at and a
	// separator up to at and the byte after the separator. The unary plus keeps SQLite from
	// reading every track of root through its index, so it looks the paths up in theirs.
	return s.loadIndex(ctx, `
		SELECT path, size, mtime, probed, gain_read FROM tracks
		WHERE +root = ? AND (path = ? OR (path >= ? AND path < ?))`,
		root, []byte(at), []byte(at+string(filepath.Separator)), []byte(at+string(filepath.Separator+1)))
}

// scanTree walks one tree and indexes the files that changed: workers read them while one
// writer saves what they read. Once the walk has seen every file, the known tracks it did not
// see are removed. A file whose read stalls stops the walk and the reads, as a share that
// stopped answering would stall each of them. The tree is then listed as missing, and its
// tracks are kept.
//
// Parameters:
//   - ctx: stops the walk, the reads and the writes.
//   - at: the tree, with the index's entry for every track in it.
//   - res: the result the counts and errors are added to.
//   - found: is called for each audio file the walk comes to.
//
// Returns:
//   - error: the walk or write failure.
func (s *Scanner) scanTree(ctx context.Context, at *tree, res *source.ScanResult, found func()) error {
	jobs := make(chan job)
	// A batch of room lets the workers keep reading while the writer commits the last batch.
	outcomes := make(chan outcome, batchSize)

	// A stall ends the walk and the reads, while the writer saves what was read before it.
	stuck, readCtx := newStall(ctx)
	defer stuck.stop()

	var workers, writer sync.WaitGroup

	for range s.workers {
		workers.Go(func() { s.work(readCtx, at.dir, at.root, jobs, outcomes, stuck.record) })
	}

	var writeErr error

	writer.Go(func() { writeErr = s.collect(ctx, outcomes, res) })

	walk := newWalker(at.root, at.known, jobs, s.playable, found)

	walk.start = at.start

	walkErr := fs.WalkDir(at.dir.FS(), at.start, func(rel string, entry fs.DirEntry, err error) error {
		return walk.visit(readCtx, at.dir, rel, entry, err)
	})

	close(jobs)
	workers.Wait()
	close(outcomes)
	writer.Wait()

	res.Unchanged += walk.unchanged

	res.Errors = appendCapped(res.Errors, walk.errors...)

	res.Failed += len(walk.errors)

	folder := filepath.Join(at.root, filepath.FromSlash(at.start))

	stallErr := stuck.failed()
	if stallErr != nil && ctx.Err() == nil {
		return stalledTree(res, folder, stallErr, writeErr)
	}

	err := errors.Join(walkErr, writeErr)
	if err != nil {
		return fmt.Errorf("scan %s: %w", folder, err)
	}

	if walk.incomplete {
		return nil
	}

	removed, err := s.prune(ctx, at.known, walk.seen)

	res.Removed += removed

	return err
}

// emptied reports whether a music folder holds nothing at all while the index holds tracks under
// it, as the mount point of a share that is not mounted does: an empty folder on the local disk.
// A scan takes it for missing rather than pruning every track of the share.
//
// Parameters:
//   - dir: the music folder, opened.
//   - known: the index's entry for every track under it.
//
// Returns:
//   - bool: whether the folder is empty and the index holds tracks under it.
func emptied(dir *os.Root, known map[string]indexed) bool {
	if len(known) == 0 {
		return false
	}

	folder, err := dir.Open(".")
	if err != nil {
		return false
	}

	defer folder.Close()

	names, err := folder.Readdirnames(1)

	return len(names) == 0 && errors.Is(err, io.EOF)
}

// subtrees returns where the walks of a scan of paths inside root start. Each start is a path
// relative to root with forward slashes, in order. It leaves out the paths inside another,
// outside root or under a hidden name, which no scan indexes. Root itself starts at ".", which
// covers every other path.
//
// Parameters:
//   - root: the music folder.
//   - paths: the absolute paths.
//
// Returns:
//   - []string: the starts, or nil when no path is left.
func subtrees(root string, paths []string) []string {
	wanted := make(map[string]bool, len(paths))

	for _, each := range paths {
		rel, err := filepath.Rel(root, each)
		if err != nil || !filepath.IsLocal(rel) && rel != "." {
			continue
		}

		rel = filepath.ToSlash(rel)
		if rel == "." {
			return []string{"."}
		}

		if !hiddenPath(rel) {
			wanted[rel] = true
		}
	}

	var starts []string

	for rel := range wanted {
		if !insideAny(rel, wanted) {
			starts = append(starts, rel)
		}
	}

	slices.Sort(starts)

	return starts
}

// insideAny reports whether a folder in set holds rel.
//
// Parameters:
//   - rel: the path, with forward slashes.
//   - set: the other paths.
//
// Returns:
//   - bool: whether a folder above rel is in set.
func insideAny(rel string, set map[string]bool) bool {
	for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
		if set[dir] {
			return true
		}
	}

	return false
}

// hiddenPath reports whether a path inside a music folder has a hidden name, or lies under one,
// as a scan of the folder skips.
//
// Parameters:
//   - rel: the path, with forward slashes.
//
// Returns:
//   - bool: whether a part of rel starts with a dot.
func hiddenPath(rel string) bool {
	return slices.ContainsFunc(strings.Split(rel, "/"), func(part string) bool {
		return part != "." && strings.HasPrefix(part, ".")
	})
}

// stalledTree reports a tree whose scan stopped at a file that stalled. The file failed. The
// tree is missing, so its tracks are kept.
//
// Parameters:
//   - res: the result the failure is added to.
//   - folder: the tree's folder.
//   - stallErr: the stalled read's failure.
//   - writeErr: the write failure, or nil.
//
// Returns:
//   - error: the write failure, or nil.
func stalledTree(res *source.ScanResult, folder string, stallErr, writeErr error) error {
	res.Failed++

	res.Errors = appendCapped(res.Errors, stallErr)
	res.Missing = append(res.Missing, folder)

	if writeErr != nil {
		return fmt.Errorf("scan %s: %w", folder, writeErr)
	}

	return nil
}
