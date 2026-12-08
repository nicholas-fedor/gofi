// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fsnotify/fsnotify"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// notifier reports the changes in watched folders, as [fsnotify.Watcher] does. A folder's watch
// covers the folder's own entries, not those of the folders under it.
type notifier interface {
	// Add watches a folder.
	Add(name string) error
	// Remove drops the watch of a folder.
	Remove(name string) error
	// Close drops every watch and closes the channels.
	Close() error
	// Events returns the changes.
	Events() <-chan fsnotify.Event
	// Errors returns the failures, such as [fsnotify.ErrEventOverflow].
	Errors() <-chan error
}

// fsNotifier is a notifier backed by fsnotify: inotify on Linux, kqueue on macOS and
// ReadDirectoryChangesW on Windows.
type fsNotifier struct {
	// watcher is the fsnotify watcher.
	watcher *fsnotify.Watcher
}

// fsNotifier reports the changes the folders are watched for.
var _ notifier = (*fsNotifier)(nil)

// created takes in a path that appeared in a watched folder. A new folder is watched at once,
// with every folder under it. It is rescanned whole, which covers the files written into it
// before its watch was added. A new file is rescanned alone.
//
// Parameters:
//   - ctx: stops the walk of a new folder.
//   - root: the music folder.
//   - path: the new path.
func (l *loop) created(ctx context.Context, root, path string) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		l.changedFile(root, path)

		return
	}

	err = l.watchTree(ctx, root, path)
	if limitReached(err) {
		l.fallBack(root, err)
		l.resetTicker()
		l.report()
	}

	l.mark(root, path)
}

// changedFile takes in a file that changed, appeared or disappeared in a watched folder, which is
// rescanned when a decoder reads its kind of file.
//
// Parameters:
//   - root: the music folder.
//   - path: the file.
func (l *loop) changedFile(root, path string) {
	if audio.CodecForName(path) == audio.CodecUnknown {
		return
	}

	l.mark(root, path)
}

// event takes in one change in a watched folder. Changes under a hidden name, which no scan
// indexes, and changes of a file's mode or owner, which no scan reads, are dropped.
//
// Parameters:
//   - ctx: stops the walk of a new folder.
//   - event: the change.
func (l *loop) event(ctx context.Context, event fsnotify.Event) {
	root, ok := l.rootOf(event.Name)
	if !ok || l.polled[root] {
		return
	}

	rel, err := filepath.Rel(root, event.Name)
	if err != nil || hidden(rel) {
		return
	}

	switch {
	case event.Has(fsnotify.Create):
		l.created(ctx, root, event.Name)
	case event.Has(fsnotify.Remove), event.Has(fsnotify.Rename):
		l.removed(ctx, root, event.Name)
	case event.Has(fsnotify.Write):
		l.changedFile(root, event.Name)
	default:
		// A change of mode or owner changes nothing a scan reads.
	}
}

// lost takes in the end of the notifier's changes, which only a closed notifier sends: every
// folder is then checked on a timer.
func (l *loop) lost() {
	l.fs = nil
	clear(l.watched)

	for _, root := range l.plan.roots {
		l.polled[root] = true
	}

	l.resetTicker()
	l.report()
}

// removed takes in a path that disappeared from a watched folder, removed or moved out. A watched
// folder loses its watches and every track under it, and a file its track. A music folder that
// itself disappeared is missing. It is checked on a timer until it holds files again, and its
// tracks are kept meanwhile.
//
// A watched folder still there is watched again. A folder renamed shares its inode with its new
// name. The new name's watch may be added before the notifier reads the old folder's move. Then
// the notifier reports that move under the new name, whose folder is still there.
//
// Parameters:
//   - ctx: stops the walk of a folder watched again.
//   - root: the music folder.
//   - path: the path that disappeared.
func (l *loop) removed(ctx context.Context, root, path string) {
	_, folder := l.watched[path]

	switch {
	case path == root:
		l.lose(root)
	case folder:
		l.unwatchTree(path)
		l.mark(root, path)

		info, err := os.Lstat(path)
		if err == nil && info.IsDir() {
			l.created(ctx, root, path)
		}
	default:
		l.changedFile(root, path)
	}
}

// watchFailed takes in a failure of the notifier. Changes lost to a full queue rescan every
// watched folder whole, and any other failure is logged.
//
// Parameters:
//   - err: the failure.
func (l *loop) watchFailed(err error) {
	if !errors.Is(err, fsnotify.ErrEventOverflow) {
		l.w.log.Debug().Err(err).Msg("the watch failed")

		return
	}

	for _, root := range l.plan.roots {
		if !l.polled[root] {
			l.mark(root, root)
		}
	}
}

// hidden reports whether a path inside a music folder has a hidden name, or lies under one.
//
// Parameters:
//   - rel: the path relative to the music folder.
//
// Returns:
//   - bool: whether a part of rel starts with a dot.
func hidden(rel string) bool {
	return slices.ContainsFunc(strings.Split(filepath.ToSlash(rel), "/"), func(part string) bool {
		return part != "." && strings.HasPrefix(part, ".")
	})
}

// Add watches a folder.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: the failure, such as the watch limit.
func (n *fsNotifier) Add(name string) error {
	return n.watcher.Add(name) //nolint:wrapcheck // The loop tells the watch limit apart, and wraps the rest.
}

// Close drops every watch and closes the channels.
//
// Returns:
//   - error: the close failure.
func (n *fsNotifier) Close() error {
	err := n.watcher.Close()
	if err != nil {
		return fmt.Errorf("close the watch: %w", err)
	}

	return nil
}

// Errors returns the failures.
//
// Returns:
//   - <-chan error: the failures.
func (n *fsNotifier) Errors() <-chan error {
	return n.watcher.Errors
}

// Events returns the changes.
//
// Returns:
//   - <-chan fsnotify.Event: the changes.
func (n *fsNotifier) Events() <-chan fsnotify.Event {
	return n.watcher.Events
}

// Remove drops the watch of a folder.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: [fsnotify.ErrNonExistentWatch] for a folder not watched, or the failure.
func (n *fsNotifier) Remove(name string) error {
	return n.watcher.Remove(name) //nolint:wrapcheck // The loop tells a watch already gone apart.
}

// openFS opens a notifier backed by fsnotify.
//
// Returns:
//   - *fsNotifier: the notifier.
//   - error: the failure to open it, such as too many inotify instances.
func openFS() (*fsNotifier, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("open a watch: %w", err)
	}

	return &fsNotifier{watcher: watcher}, nil
}
