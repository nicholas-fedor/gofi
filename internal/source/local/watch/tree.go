// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/fsnotify/fsnotify"
)

// The reasons a music folder is checked on a timer rather than watched.
var (
	// errGone reports a music folder that disappeared, or that a scan reported as missing, such as
	// a share that is not mounted.
	errGone = errors.New("the music folder is missing")
	// errNoWatch reports that the folders cannot be watched at all.
	errNoWatch = errors.New("no watch could be opened")
)

// fallBack checks a music folder on a timer rather than watching it, and drops its watches. The
// watch limit is logged once, since every folder after the first meets it too.
//
// Parameters:
//   - root: the music folder.
//   - err: why it cannot be watched.
func (l *loop) fallBack(root string, err error) {
	l.unwatchTree(root)

	l.polled[root] = true

	switch {
	case !limitReached(err):
		l.w.log.Debug().Err(err).Str(keyFolder, root).Msg("checking the music folder on a timer")
	case l.limitLogged:
		// The limit was logged for an earlier folder.
	default:
		l.limitLogged = true

		l.w.log.Warn().Err(err).
			Msg("the watch limit is reached, so gofi checks the music folders on a timer instead")
	}
}

// ready opens the notifier the first time a folder is watched. A failure is logged once, and
// every folder is then checked on a timer.
//
// Returns:
//   - bool: whether there is a notifier.
func (l *loop) ready() bool {
	if l.opened {
		return l.fs != nil
	}

	l.opened = true

	opened, err := l.w.open()
	if err != nil {
		l.w.log.Warn().Err(err).Msg("cannot watch the music folders, so gofi checks them on a timer instead")

		return false
	}

	l.fs = opened

	return true
}

// rootOf returns the music folder a path lies in, the deepest one when the folders nest.
//
// Parameters:
//   - path: the path.
//
// Returns:
//   - string: the music folder.
//   - bool: whether path lies in one.
func (l *loop) rootOf(path string) (string, bool) {
	found := ""

	for _, root := range l.plan.roots {
		if within(path, root) && len(root) > len(found) {
			found = root
		}
	}

	return found, found != ""
}

// unwatchAll drops every watch and every check on a timer.
func (l *loop) unwatchAll() {
	for path := range l.watched {
		l.unwatch(path)
	}

	clear(l.polled)
	clear(l.missing)
}

// unwatch drops the watch of one folder.
//
// Parameters:
//   - path: the watched folder.
func (l *loop) unwatch(path string) {
	delete(l.watched, path)

	err := l.fs.Remove(path)
	if err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
		// The kernel drops the watch of a folder that is removed, before gofi hears of it.
		l.w.log.Debug().Err(err).Str(keyFolder, path).Msg("could not drop a watch")
	}
}

// unwatchTree drops the watches of a folder and every folder under it.
//
// Parameters:
//   - dir: the folder.
func (l *loop) unwatchTree(dir string) {
	for path := range l.watched {
		if within(path, dir) {
			l.unwatch(path)
		}
	}
}

// watchAll watches each music folder, or checks it on a timer when watching it cannot work.
//
// Parameters:
//   - ctx: stops the walks.
func (l *loop) watchAll(ctx context.Context) {
	for _, root := range l.plan.roots {
		l.watchRoot(ctx, root)
	}
}

// watchRoot watches a music folder, or checks it on a timer when it is one of these:
//   - a folder on a network or FUSE file system, whose changes made on other hosts raise no events.
//   - a folder that cannot be read.
//   - every folder once the watch limit is reached or no watch can be opened.
//
// The type of the folder's file system is one statfs call, which ctx does not stop.
//
// Parameters:
//   - ctx: stops the walk.
//   - root: the music folder.
func (l *loop) watchRoot(ctx context.Context, root string) {
	if !l.ready() {
		l.fallBack(root, errNoWatch)

		return
	}

	remote, err := l.w.network(root)

	switch {
	case err != nil:
		l.fallBack(root, err)
	case remote:
		l.polled[root] = true
	default:
		err = l.watchTree(ctx, root, root)
		if err != nil {
			l.fallBack(root, err)
		}
	}
}

// watchEntry watches one folder a walk of dir comes to. A folder under dir that cannot be
// watched is left out with what it holds.
//
// Parameters:
//   - root: the music folder.
//   - dir: the folder the walk started from.
//   - path: the entry's path.
//   - entry: the entry.
//   - walkErr: the walk's failure to read the entry, or nil.
//
// Returns:
//   - error: the failure to read or watch dir itself, or the watch limit, either of which ends the
//     walk, [fs.SkipDir] to leave out a folder, or nil.
func (l *loop) watchEntry(root, dir, path string, entry fs.DirEntry, walkErr error) error {
	if pass, err := passEntry(dir, path, entry, walkErr); pass {
		return err
	}

	err := l.fs.Add(path)

	switch {
	case err == nil:
		l.watched[path] = root

		return nil
	case limitReached(err) || path == dir:
		return fmt.Errorf("add a watch: %w", err)
	default:
		return fs.SkipDir
	}
}

// watchTree watches a folder of a music folder and every folder under it. A folder under dir
// that cannot be watched is left out with what it holds.
//
// Parameters:
//   - ctx: stops the walk.
//   - root: the music folder.
//   - dir: the folder, which is root itself or a folder inside it.
//
// Returns:
//   - error: the failure to read or watch dir itself, the watch limit, or the cancellation of
//     ctx.
func (l *loop) watchTree(ctx context.Context, root, dir string) error {
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		return l.watchEntry(root, dir, path, entry, walkErr)
	})
	if err != nil {
		return fmt.Errorf("watch %s: %w", dir, err)
	}

	return nil
}

// found reports whether a missing music folder holds files again, such as when its share is mounted
// at last.
//
// Then it takes the folder as a new one. The type of its file system is read afresh, so it is
// watched when it is local and checked on a timer when it is a network share.
//
// Parameters:
//   - ctx: stops the walk of a folder watched again.
//   - root: the missing music folder.
//
// Returns:
//   - bool: whether the folder holds files again, so it is rescanned.
func (l *loop) found(ctx context.Context, root string) bool {
	if !holdsFiles(root) {
		return false
	}

	delete(l.missing, root)
	delete(l.polled, root)

	l.watchRoot(ctx, root)

	return true
}

// lose takes in a music folder that is missing.
//
// It disappeared while watched, or a scan reported it as missing. A share that is not mounted is
// such a folder. A watch would go on watching its empty mount point.
//
// Its watches are dropped and it is checked on a timer. Each check looks for files in it before it
// rescans it. Its tracks are kept, since the scan finds it missing.
//
// Parameters:
//   - root: the music folder.
func (l *loop) lose(root string) {
	if !l.plan.watch || !slices.Contains(l.plan.roots, root) || l.missing[root] {
		return
	}

	l.fallBack(root, errGone)

	l.missing[root] = true

	l.resetTicker()
	l.report()
}

// passEntry reports whether a walk that watches folders passes over an entry:
//   - a file that needs no watch.
//   - a folder under the walk's start that cannot be read, which has nothing a scan indexes.
//   - a hidden folder, which scans skip.
//
// Parameters:
//   - dir: the folder the walk started from.
//   - path: the entry's path.
//   - entry: the entry.
//   - walkErr: the walk's failure to read the entry, or nil.
//
// Returns:
//   - bool: whether the entry is passed over.
//   - error: what the walk returns for an entry passed over. That is walkErr for dir itself, which
//     ends the walk, [fs.SkipDir] for a hidden folder, or nil.
func passEntry(dir, path string, entry fs.DirEntry, walkErr error) (bool, error) {
	switch {
	case walkErr != nil && path == dir:
		return true, walkErr
	case walkErr != nil:
		return true, nil //nolint:nilerr // A folder that cannot be read holds nothing a scan indexes.
	case !entry.IsDir():
		return true, nil
	case path != dir && strings.HasPrefix(entry.Name(), "."):
		return true, fs.SkipDir
	default:
		return false, nil
	}
}

// limitReached reports whether a watch failed because the system allows no more. The limit is
// inotify's max_user_watches on Linux, and elsewhere the open files, of which kqueue needs one per
// watch.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether err is the watch limit.
func limitReached(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EMFILE)
}

// within reports whether path is dir or lies under it.
//
// Parameters:
//   - path: the path.
//   - dir: the folder.
//
// Returns:
//   - bool: whether path is in dir.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// holdsFiles reports whether a folder can be read and has at least one entry.
//
// Parameters:
//   - path: the folder.
//
// Returns:
//   - bool: whether the folder holds anything.
func holdsFiles(path string) bool {
	dir, err := os.Open(path)
	if err != nil {
		return false
	}

	defer dir.Close()

	names, err := dir.Readdirnames(1)

	return err == nil && len(names) > 0
}
