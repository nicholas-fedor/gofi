// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// walker visits the files of one folder in the order the index lists their paths. It queues the
// ones that changed, and the unchanged ones whose header or loudness tags were never read.
type walker struct {
	// index is the index's entries for the tracks under the folder, in path order.
	index *entries
	// playable reports whether a file name is one the scanner reads.
	playable func(name string) bool
	// found is called for each audio file the walk comes to, changed or not.
	found func()
	jobs  chan<- job
	root  string
	// start is the folder the walk starts from, inside root, with forward slashes, or "." for root
	// itself.
	start      string
	errors     []error
	unchanged  int
	incomplete bool
}

// newWalker returns a walker for the folder root that queues the files that changed since the
// index's entries were written. It walks the whole folder unless its start is set to a folder
// inside it.
//
// Parameters:
//   - root: the folder being walked.
//   - index: the index's entries for the tracks the walk covers.
//   - jobs: where changed files are queued.
//   - playable: reports whether a file name is one the scanner reads.
//   - found: is called for each audio file the walk comes to, changed or not.
//
// Returns:
//   - *walker: a walker that has seen nothing yet.
func newWalker(
	root string, index *entries, jobs chan<- job, playable func(name string) bool, found func(),
) *walker {
	return &walker{
		index:      index,
		playable:   playable,
		found:      found,
		jobs:       jobs,
		root:       root,
		start:      ".",
		errors:     nil,
		unchanged:  0,
		incomplete: false,
	}
}

// descend visits an entry and, when it is a folder the scan reads, everything under it. A folder's
// entries are visited in the order the index lists the paths under them.
//
// Parameters:
//   - ctx: stops the walk.
//   - dir: the folder being scanned.
//   - rel: the entry's path inside the folder, with forward slashes.
//   - entry: the entry.
//
// Returns:
//   - error: what stops the walk, or nil.
func (w *walker) descend(ctx context.Context, dir *os.Root, rel string, entry fs.DirEntry) error {
	err := w.visit(ctx, dir, rel, entry, nil)
	if err != nil || !entry.IsDir() {
		if entry.IsDir() && errors.Is(err, fs.SkipDir) {
			return nil
		}

		return err
	}

	children, err := readDir(dir, rel)
	if err != nil {
		err = w.visit(ctx, dir, rel, entry, err)
		if err != nil {
			return err
		}
	}

	slices.SortFunc(children, inPathOrder)

	for _, child := range children {
		under := child.Name()
		if rel != "." {
			under = rel + "/" + under
		}

		err = w.descend(ctx, dir, under, child)
		if err != nil {
			return err
		}
	}

	return nil
}

// queue sends a file the scan reads to the workers to be read whole when it changed since the last
// scan.
//
// It sends an unchanged file whose header or loudness tags were never read, to read only those. A
// file that cannot be found is an error of the walk, which goes on.
//
// Parameters:
//   - ctx: stops the walk while it reads the index or waits for a worker.
//   - dir: the folder being scanned.
//   - rel: the file's path inside the folder.
//   - entry: the file's entry in its folder.
//
// Returns:
//   - error: ctx's error or the failure to read the index, or nil.
func (w *walker) queue(ctx context.Context, dir *os.Root, rel string, entry fs.DirEntry) error {
	info, err := stat(dir, rel, entry)
	if err != nil {
		w.errors = append(w.errors, err)

		return nil
	}

	path := filepath.Join(w.root, filepath.FromSlash(rel))

	w.found()

	old, existed, err := w.index.take(ctx, path)
	if err != nil {
		return err
	}

	queued := job{rel: rel, path: path, existed: existed, refresh: refresh{header: false, tags: false}}

	if existed && old.version == (stamp{size: info.Size(), mtime: info.ModTime().UnixNano()}) {
		// The index has the file's current tags. A scan may not have read its header or its
		// loudness tags yet.
		queued.refresh = refresh{header: !old.probed, tags: !old.tagsRead}

		if queued.refresh == (refresh{}) {
			w.unchanged++

			return nil
		}
	}

	select {
	case w.jobs <- queued:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("walk: %w", ctx.Err())
	}
}

// visit handles one walk entry.
//
// Parameters:
//   - ctx: ends the walk.
//   - dir: the music folder.
//   - rel: the entry's path inside the folder.
//   - entry: the entry.
//   - walkErr: why the walk could not read the entry, or nil.
//
// Returns:
//   - error: [fs.SkipDir] to pass over a folder, or the failure that ends the walk.
func (w *walker) visit(ctx context.Context, dir *os.Root, rel string, entry fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		return w.walkFailed(rel, walkErr)
	}

	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("walk: %w", err)
	}

	read, err := audioFile(dir, rel, entry, w.playable)

	switch {
	case errors.Is(err, fs.SkipDir):
		return err
	case err != nil:
		w.errors = append(w.errors, err)

		return nil
	case !read:
		return nil
	default:
		return w.queue(ctx, dir, rel, entry)
	}
}

// walk visits the walker's start and everything under it, files and folders alike.
//
// It visits them in the order the index lists their paths, byte by byte. The walk then finds each
// file's entry as it reads the index from its first path to its last. A folder that cannot be read
// is visited once more with the failure.
//
// Parameters:
//   - ctx: stops the walk.
//   - dir: the folder being scanned.
//
// Returns:
//   - error: what stops the walk, or nil.
func (w *walker) walk(ctx context.Context, dir *os.Root) error {
	info, err := dir.Stat(w.start)
	if err != nil {
		return w.visit(ctx, dir, w.start, nil, err)
	}

	return w.descend(ctx, dir, w.start, fs.FileInfoToDirEntry(info))
}

// walkFailed handles an entry the walk could not read.
//
// Parameters:
//   - rel: the entry's path inside the folder.
//   - walkErr: why the walk could not read it.
//
// Returns:
//   - error: walkErr for the folder the walk starts from, or nil so the walk goes on past a
//     subfolder. A start inside the music folder that is gone is no error. The walk then ends
//     having seen nothing, so every track under it is pruned. The music folder itself is never
//     pruned that way.
func (w *walker) walkFailed(rel string, walkErr error) error {
	if rel == w.start {
		if w.start != "." && errors.Is(walkErr, fs.ErrNotExist) {
			return nil
		}

		return walkErr
	}

	// An unreadable subfolder hides files, so the folder must not be pruned.
	w.errors = append(w.errors, walkErr)
	w.incomplete = true

	return nil
}

// stat returns what a file's entry describes. The entry of a regular file already provides it,
// which saves resolving the path again one folder at a time. A symlink is followed, as long as it
// stays inside the folder.
//
// Parameters:
//   - dir: the folder being scanned.
//   - rel: the file's path inside the folder.
//   - entry: the file's entry in its folder.
//
// Returns:
//   - [fs.FileInfo]: the file's size, mode, and change time.
//   - error: the failure to read them.
func stat(dir *os.Root, rel string, entry fs.DirEntry) (fs.FileInfo, error) {
	if entry.Type().IsRegular() {
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", rel, err)
		}

		return info, nil
	}

	info, err := dir.Stat(rel)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", rel, err)
	}

	return info, nil
}

// audioFile reports whether a scan reads entry.
//
// Hidden entries, folders, and files without a known audio codec are passed over. A regular file is
// read, and so is a symlink that resolves to one inside dir. Only a symlink is looked up, and a
// regular file costs no system call.
//
// Parameters:
//   - dir: the folder being walked.
//   - rel: the entry's path inside the folder.
//   - entry: the entry.
//   - playable: reports whether a file name is one the scanner reads.
//
// Returns:
//   - bool: true when a scan reads entry.
//   - error: [fs.SkipDir] for a hidden folder or the failure to follow a symlink, either of which
//     is handed back to [fs.WalkDir] for the walk to go on past.
func audioFile(dir *os.Root, rel string, entry fs.DirEntry, playable func(name string) bool) (bool, error) {
	hidden := rel != "." && strings.HasPrefix(entry.Name(), ".")

	switch {
	case entry.IsDir() && hidden:
		return false, fs.SkipDir
	case entry.IsDir(), hidden, !playable(entry.Name()):
		return false, nil
	case entry.Type().IsRegular():
		return true, nil
	default:
		// os.Root refuses a symlink that leads out of the folder.
		info, err := dir.Stat(rel)
		if err != nil {
			return false, fmt.Errorf("stat %s: %w", rel, err)
		}

		return info.Mode().IsRegular(), nil
	}
}

// inPathOrder orders two entries of one folder as the index orders the paths under them.
//
// The index compares whole paths byte by byte, where a separator follows a folder's name. When both
// are folders, Album (Deluxe) comes before Album, because a space sorts before the separator.
//
// Parameters:
//   - entry: an entry.
//   - other: another entry of the same folder.
//
// Returns:
//   - int: a negative number when the paths under entry come first, and a positive one when
//     those under other do.
func inPathOrder(entry, other fs.DirEntry) int {
	name, otherName := entry.Name(), other.Name()
	shared := min(len(name), len(otherName))

	order := strings.Compare(name[:shared], otherName[:shared])
	if order != 0 {
		return order
	}

	return cmp.Compare(pathByte(entry, shared), pathByte(other, shared))
}

// pathByte returns the byte at a place in the indexed paths under an entry, counted from the start
// of the entry's name.
//
// Parameters:
//   - entry: the entry.
//   - at: the place, up to the length of the entry's name.
//
// Returns:
//   - int: the byte of the name. After the name, it is the separator for a folder, and -1 for a
//     file, whose path ends with its name.
func pathByte(entry fs.DirEntry, at int) int {
	name := entry.Name()

	switch {
	case at < len(name):
		return int(name[at])
	case entry.IsDir():
		return filepath.Separator
	default:
		return -1
	}
}

// readDir returns the entries of a folder inside a music folder, in no order.
//
// Parameters:
//   - dir: the music folder.
//   - rel: the folder's path inside it, with forward slashes.
//
// Returns:
//   - []fs.DirEntry: the entries read, which a failure may cut short.
//   - error: the failure to open or read the folder.
func readDir(dir *os.Root, rel string) ([]fs.DirEntry, error) {
	folder, err := dir.Open(rel)
	if err != nil {
		return nil, fmt.Errorf("open folder: %w", err)
	}

	defer folder.Close()

	children, err := folder.ReadDir(-1)
	if err != nil {
		return children, fmt.Errorf("read folder: %w", err)
	}

	return children, nil
}
