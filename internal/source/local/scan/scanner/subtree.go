// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// tree is the part of a music folder one walk covers, which is the whole folder or a folder or file
// inside it.
type tree struct {
	// dir is the music folder, open.
	dir *os.Root
	// index is the index's entries for the tracks under start, in path order.
	index *entries
	// root is the music folder's path, which the index stores its tracks under.
	root string
	// start is where the walk starts, inside root, with forward slashes, or "." for root itself.
	start string
}

// ScanDirs indexes the folders and files paths names inside the music folder root, such as the ones
// a watch of the folder saw change.
//
// It follows the rules of [Scanner.Scan]. Unchanged files are skipped, and so are hidden files,
// hidden folders, and files no decoder reads.
//
// Tracks whose files are missing from a path that was walked whole are removed, and every track
// under a path that is gone is removed too. Tracks of other music folders are left as they are.
//
// A path that is root itself scans the whole folder. A path inside another, outside root, or under
// a hidden name is left out.
//
// A music folder that cannot be opened is listed as missing. A music folder scanned whole is listed
// too when it is empty while the index has tracks under it, and its tracks are kept.
//
// Parameters:
//   - ctx: stops the scan.
//   - root: the music folder.
//   - paths: the absolute paths of the folders and files to scan.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: the cancellation of ctx, or the index read, walk, or write failure.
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
		at := &tree{dir: dir, index: s.entriesUnder(root, start), root: root, start: start}

		gone := false

		if start == "." {
			gone, err = at.emptied(ctx)
			if err != nil {
				return res, err
			}
		}

		if gone {
			res.Missing = append(res.Missing, root)

			continue
		}

		err = s.scanTree(ctx, at, &res, found)
		if err != nil {
			return res, err
		}
	}

	return res, nil
}

// scanTree indexes the files of one tree that changed, and then files the albums of its folders
// under their artists.
//
// Parameters:
//   - ctx: stops the walk, the reads, and the writes.
//   - at: the tree, with the index's entry for every track in it.
//   - res: the result the counts and errors are added to.
//   - found: is called for each audio file the walk comes to.
//
// Returns:
//   - error: the walk or write failure.
func (s *Scanner) scanTree(ctx context.Context, at *tree, res *source.ScanResult, found func()) error {
	// The folder is found before the walk, because a share that stalls during it would block here.
	folder := at.folder()

	err := s.indexTree(ctx, at, res, found)
	if err != nil {
		return err
	}

	return s.regroup(ctx, folder)
}

// indexTree walks one tree and indexes the files that changed.
//
// Workers read them while one writer saves what they read. Once the walk has seen every file, the
// known tracks it did not see are removed. A file whose read stalls stops the walk and the reads,
// and the tree is listed as missing with its tracks kept.
//
// Parameters:
//   - ctx: stops the walk, the reads, and the writes.
//   - at: the tree, with the index's entry for every track in it.
//   - res: the result the counts and errors are added to.
//   - found: is called for each audio file the walk comes to.
//
// Returns:
//   - error: the walk or write failure.
func (s *Scanner) indexTree(ctx context.Context, at *tree, res *source.ScanResult, found func()) error {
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

	walk := newWalker(at.root, at.index, jobs, s.playable, found)

	walk.start = at.start

	walkErr := walk.walk(readCtx, at.dir)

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

	// The walk has passed every file. The entries it has not come to are for files that are gone
	// too.
	err = at.index.rest(ctx)
	if err != nil {
		return err
	}

	removed, err := s.prune(ctx, at.index.gone)

	res.Removed += removed

	return err
}

// emptied reports whether a whole music folder is empty while the index has tracks under it.
//
// The mount point of a share that is not mounted is such a folder, since it is an empty folder on
// the local disk. A scan takes it for missing rather than pruning every track of the share.
//
// Parameters:
//   - ctx: bounds the read of the index.
//
// Returns:
//   - bool: whether the folder is empty and the index holds tracks under it.
//   - error: the failure to read the index.
func (t *tree) emptied(ctx context.Context) (bool, error) {
	held, err := t.index.peek(ctx)
	if err != nil || held == nil {
		return false, err
	}

	folder, err := t.dir.Open(".")
	if err != nil {
		return false, nil
	}

	defer folder.Close()

	names, err := folder.Readdirnames(1)

	return len(names) == 0 && errors.Is(err, io.EOF), nil
}

// subtrees returns where the walks of a scan of paths inside root start.
//
// Each start is a path relative to root with forward slashes, in order. It leaves out the paths
// inside another, outside root, or under a hidden name, which no scan indexes. Root itself starts
// at ".", which covers every other path.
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

// hiddenPath reports whether a path inside a music folder has a hidden name, or lies under one.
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

// stalledTree reports a tree whose scan stopped at a file that stalled. The file failed, and the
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
