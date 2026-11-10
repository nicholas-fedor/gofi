// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// walker visits the files of one folder and queues the ones that changed, and the unchanged
// ones whose header or loudness tags were never read.
type walker struct {
	// known is the index's entry for every track under the folder, by path.
	known map[string]indexed
	// playable reports whether a file name is one the scanner reads.
	playable func(name string) bool
	// found is called for each audio file the walk comes to, changed or not.
	found func()
	seen  map[string]bool
	jobs  chan<- job
	root  string
	// start is the folder the walk starts from, inside root, with forward slashes: "." for root
	// itself.
	start      string
	errors     []error
	unchanged  int
	incomplete bool
}

// newWalker returns a walker for the folder root that queues files changed since known. It
// walks the whole folder unless its start is set to a folder inside it.
//
// Parameters:
//   - root: the folder being walked.
//   - known: the index's entry for every track under root.
//   - jobs: where changed files are queued.
//   - playable: reports whether a file name is one the scanner reads.
//   - found: is called for each audio file the walk comes to, changed or not.
//
// Returns:
//   - *walker: a walker that has seen nothing yet.
func newWalker(
	root string, known map[string]indexed, jobs chan<- job, playable func(name string) bool, found func(),
) *walker {
	return &walker{
		known:      known,
		playable:   playable,
		found:      found,
		seen:       make(map[string]bool),
		jobs:       jobs,
		root:       root,
		start:      ".",
		errors:     nil,
		unchanged:  0,
		incomplete: false,
	}
}

// queue sends a file the scan reads to the workers to be read whole when it changed since the
// last scan. It sends an unchanged file whose header or loudness tags were never read, to read only
// those. A file that cannot be found is an error of the walk, which goes on.
//
// Parameters:
//   - ctx: stops the walk while it waits for a worker.
//   - dir: the folder being scanned.
//   - rel: the file's path inside the folder.
//   - entry: the file's entry in its folder.
//
// Returns:
//   - error: ctx's error, or nil.
func (w *walker) queue(ctx context.Context, dir *os.Root, rel string, entry fs.DirEntry) error {
	info, err := stat(dir, rel, entry)
	if err != nil {
		w.errors = append(w.errors, err)

		return nil
	}

	path := filepath.Join(w.root, filepath.FromSlash(rel))

	w.seen[path] = true

	w.found()

	old, existed := w.known[path]
	queued := job{rel: rel, path: path, existed: existed, refresh: refresh{header: false, gain: false}}

	if existed && old.version == (stamp{size: info.Size(), mtime: info.ModTime().UnixNano()}) {
		// The index holds the file's current tags, but no scan may have read its header or its
		// loudness tags yet.
		queued.refresh = refresh{header: !old.probed, gain: !old.gainRead}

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

// walkFailed handles an entry the walk could not read.
//
// Returns:
//   - error: walkErr for the folder the walk starts from, or nil so the walk goes on past a
//     subfolder. A start inside the music folder that is gone is no error: the walk ends having
//     seen nothing, so every track under it is pruned. The music folder itself is never pruned
//     that way.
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

// stat returns what a file's entry describes. The entry of a regular file already holds it,
// which saves resolving the path again one folder at a time. A symlink is followed, as long as
// it stays inside the folder.
//
// Parameters:
//   - dir: the folder being scanned.
//   - rel: the file's path inside the folder.
//   - entry: the file's entry in its folder.
//
// Returns:
//   - [fs.FileInfo]: the file's size, mode and change time.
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

// audioFile reports whether a scan reads entry. Hidden entries, folders and files without a
// known audio codec are passed over. A regular file is read, and so is a symlink that resolves
// to one inside dir. Only a symlink is looked up, so a regular file costs no system call.
//
// Parameters:
//   - dir: the folder being walked.
//   - rel: the entry's path inside the folder.
//   - entry: the entry.
//   - playable: reports whether a file name is one the scanner reads.
//
// Returns:
//   - bool: true when a scan reads entry.
//   - error: [fs.SkipDir] for a hidden folder, which the walk hands back to [fs.WalkDir], or the
//     failure to follow a symlink, which the walk goes on past.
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
