// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fsnotify/fsnotify"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
)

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

// changedFile takes in a file that changed, appeared or went away in a watched folder, which is
// rescanned when a decoder reads its kind of file.
//
// Parameters:
//   - root: the music folder.
//   - path: the file.
func (l *loop) changedFile(root, path string) {
	if codecs.ForName(path) == media.CodecUnknown {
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

// removed takes in a path that went away from a watched folder, removed or moved out. A watched
// folder loses its watches and every track under it, and a file its track. A music folder that
// itself went away is missing. It is checked on a timer until it holds files again, and its
// tracks are kept meanwhile.
//
// A watched folder still there is watched again. A folder renamed shares its inode with its new
// name. The new name's watch may be added before the notifier reads the old folder's move. Then
// the notifier reports that move under the new name, whose folder never went away.
//
// Parameters:
//   - ctx: stops the walk of a folder watched again.
//   - root: the music folder.
//   - path: the path that went away.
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
