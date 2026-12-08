// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestRunStartup covers the start of a watch:
//   - every music folder is rescanned whole once.
//   - a local folder is watched with every folder under it but the hidden ones.
//   - a folder on a network share is checked on a timer, every 15 minutes, which the status
//     reports.
func TestRunStartup(t *testing.T) {
	t.Parallel()

	local, share := musicFolder(t), musicFolder(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{local, share}, share)
		stop := r.start(t)

		synctest.Wait()

		assert.Equal(t, []call{{root: "", paths: nil, roots: []string{local, share}}}, r.index.take())
		assert.Equal(t, []string{
			local, filepath.Join(local, "Artist"), filepath.Join(local, "Artist", "Album"),
		}, r.fs.folders(), "the hidden folder is not watched")
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false}, brief(r.statuses.last()))
		assert.Equal(t, []source.WatchedFolder{{Root: local, State: source.FolderWatched}, {Root: share, State: source.FolderPolled}},
			r.statuses.last().Folders, "each folder says how it is kept current")

		time.Sleep(minutes(15) - time.Second)
		synctest.Wait()
		assert.Empty(t, r.index.take(), "no check before 15 minutes")

		time.Sleep(time.Second)
		synctest.Wait()
		assert.Equal(t, []call{{root: share, paths: []string{share}, roots: nil}}, r.index.take())

		time.Sleep(minutes(15))
		synctest.Wait()
		assert.Len(t, r.index.take(), 1, "the check repeats")

		stop()
	})
}

// TestRunDebounce covers the changes of a watched folder:
//   - a burst is rescanned once, two seconds after its last change, with each changed audio
//     file.
//   - changes of other files, of hidden paths and of modes are dropped.
//   - a burst that goes on is rescanned 30 seconds after its first change.
func TestRunDebounce(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)
	album := filepath.Join(root, "Artist", "Album")
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.flac")

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{root})
		stop := r.start(t)

		synctest.Wait()
		r.index.take()
		assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: true}, brief(r.statuses.last()))

		r.fs.events <- fsnotify.Event{Name: filepath.Join(album, "02 b.flac"), Op: fsnotify.Create}

		time.Sleep(time.Second)

		r.fs.events <- fsnotify.Event{Name: filepath.Join(album, "02 b.flac"), Op: fsnotify.Write}
		r.fs.events <- fsnotify.Event{Name: filepath.Join(album, "03 c.mp3"), Op: fsnotify.Remove}
		r.fs.events <- fsnotify.Event{Name: filepath.Join(album, "cover.jpg"), Op: fsnotify.Create}
		r.fs.events <- fsnotify.Event{Name: filepath.Join(root, ".hidden", "x.flac"), Op: fsnotify.Create}
		r.fs.events <- fsnotify.Event{Name: filepath.Join(album, "01 a.flac"), Op: fsnotify.Chmod}
		r.fs.events <- fsnotify.Event{Name: elsewhere, Op: fsnotify.Create}

		time.Sleep(defaultDebounce - time.Millisecond)
		synctest.Wait()
		assert.Empty(t, r.index.take(), "the burst has not settled")

		time.Sleep(time.Millisecond)
		synctest.Wait()
		assert.Equal(t, []call{{
			root: root, paths: []string{filepath.Join(album, "02 b.flac"), filepath.Join(album, "03 c.mp3")}, roots: nil,
		}}, r.index.take())

		for range 40 {
			r.fs.events <- fsnotify.Event{Name: filepath.Join(album, "04 d.flac"), Op: fsnotify.Write}

			time.Sleep(time.Second)
		}

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Len(t, r.index.take(), 2, "a burst of 40 seconds is rescanned at 30 seconds and once it settles")

		stop()
	})
}

// TestRunFollows covers the settings the watcher follows: local.paths, local.watch and
// local.poll_minutes alone, so a change of any other setting never wakes it.
func TestRunFollows(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRig(nil)
		stop := r.start(t)

		synctest.Wait()
		stop()

		r.cfg.mu.Lock()
		defer r.cfg.mu.Unlock()

		assert.Equal(t, [][]string{{settings.LocalPathsKey, settings.LocalWatchKey, settings.LocalPollKey}},
			r.cfg.followed)
	})
}

// TestRunSettings covers following the library settings:
//   - a new music folder rescans every folder whole once the change settles, and the one on a
//     share is checked every 5 minutes as set.
//   - the interval changes live.
//   - watching off drops every watch and check.
//   - watching on again rescans whole.
//   - no music folder rescans nothing.
//   - a failed read keeps the settings read before it.
func TestRunSettings(t *testing.T) {
	t.Parallel()

	local, share := musicFolder(t), musicFolder(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{local}, share)
		stop := r.start(t)

		synctest.Wait()
		r.index.take()

		r.change(func(s *fakeSettings) { s.roots, s.poll = []string{local, share}, 5 })
		synctest.Wait()
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(5), Watching: false}, brief(r.statuses.last()))

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Equal(t, []call{{root: "", paths: nil, roots: []string{local, share}}}, r.index.take())

		time.Sleep(minutes(5) - defaultDebounce)
		synctest.Wait()
		assert.Equal(t, []call{{root: share, paths: []string{share}, roots: nil}}, r.index.take())

		r.change(func(s *fakeSettings) { s.poll = 1 })
		time.Sleep(time.Minute)
		synctest.Wait()
		assert.Len(t, r.index.take(), 1, "checked a minute after the change")
		assert.Equal(t, source.WatchStatus{PollEvery: time.Minute, Watching: false}, brief(r.statuses.last()))

		reports := r.statuses.count()

		r.change(func(*fakeSettings) {})
		synctest.Wait()
		assert.Equal(t, reports, r.statuses.count(), "a change of another setting reports nothing")

		r.change(func(s *fakeSettings) { s.watch = false })
		time.Sleep(minutes(10))
		synctest.Wait()
		assert.Empty(t, r.index.take(), "no checks while watching is off")
		assert.Empty(t, r.fs.folders())
		assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: false}, brief(r.statuses.last()))

		r.change(func(s *fakeSettings) { s.watch = true })
		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Equal(t, []call{{root: "", paths: nil, roots: []string{local, share}}}, r.index.take())

		r.change(func(s *fakeSettings) { s.err = errFake })
		synctest.Wait()
		assert.Contains(t, r.log.String(), "could not read the library settings")
		assert.NotEmpty(t, r.fs.folders(), "the folders stay watched")

		r.change(func(s *fakeSettings) { s.err, s.roots = nil, nil })
		time.Sleep(minutes(10))
		synctest.Wait()
		assert.Empty(t, r.index.take(), "no music folder is rescanned, so the index keeps its tracks")
		assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: false}, brief(r.statuses.last()))

		stop()
	})
}

// TestRunWatchLimit covers the watch limit: a folder that meets it is checked on a timer with
// its watches dropped, and the limit is logged once in total for the two folders that meet it.
func TestRunWatchLimit(t *testing.T) {
	t.Parallel()

	first, second := musicFolder(t), musicFolder(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{first, second})
		r.fs.failAdd(filepath.Join(first, "Artist", "Album"), syscall.ENOSPC)
		r.fs.failAdd(second, syscall.ENOSPC)

		stop := r.start(t)

		synctest.Wait()
		assert.Empty(t, r.fs.folders(), "the folder's watches are dropped")
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false}, brief(r.statuses.last()))
		assert.Equal(t, 1, countOf(r.log.String(), "the watch limit is reached"))

		time.Sleep(minutes(15))
		synctest.Wait()
		assert.Len(t, r.index.take(), 3, "the startup rescan and a check of each folder")

		stop()
	})
}

// TestRunFolderChanges covers new and removed folders in a watched folder:
//   - a new folder is watched at once and rescanned whole.
//   - a removed one loses its watches and is rescanned.
//   - one reported moved that is still there stays watched.
//   - a music folder that disappeared is missing and checked on a timer.
func TestRunFolderChanges(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{root})
		stop := r.start(t)

		synctest.Wait()
		r.index.take()

		added := filepath.Join(root, "New", "Album")
		require.NoError(t, mkdir(added))

		r.fs.events <- fsnotify.Event{Name: filepath.Join(root, "New"), Op: fsnotify.Create}

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Contains(t, r.fs.folders(), added, "the folder under the new one is watched")
		assert.Equal(t, []call{{root: root, paths: []string{filepath.Join(root, "New")}, roots: nil}}, r.index.take())

		require.NoError(t, os.Rename(filepath.Join(root, "Artist"), filepath.Join(root, "Moved")))
		r.fs.events <- fsnotify.Event{Name: filepath.Join(root, "Artist"), Op: fsnotify.Rename}

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.NotContains(t, r.fs.folders(), filepath.Join(root, "Artist", "Album"))
		assert.Equal(t, []call{{root: root, paths: []string{filepath.Join(root, "Artist")}, roots: nil}}, r.index.take())

		// The notifier can report a renamed folder's move under its new name, once that name's
		// watch shares the folder's inode. The folder is still there, so it stays watched.
		r.fs.events <- fsnotify.Event{Name: filepath.Join(root, "New"), Op: fsnotify.Rename}

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Contains(t, r.fs.folders(), added, "the folder still there is watched again")
		assert.Equal(t, []call{{root: root, paths: []string{filepath.Join(root, "New")}, roots: nil}}, r.index.take())

		r.fs.errors <- fsnotify.ErrEventOverflow

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Equal(t, []call{{root: root, paths: []string{root}, roots: nil}}, r.index.take(),
			"changes lost to a full queue rescan the folder whole")

		r.fs.errors <- errFake

		r.fs.events <- fsnotify.Event{Name: root, Op: fsnotify.Remove}

		synctest.Wait()
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false, Missing: true}, brief(r.statuses.last()),
			"a music folder that went away is missing")
		assert.Empty(t, r.fs.folders())

		stop()
	})
}

// TestRunFailures covers:
//   - rescans that fail, which are logged.
//   - one that panics, which the watcher recovers from and goes on.
//   - a watcher whose notifier cannot be opened, which checks every folder on a timer.
//   - a notifier whose changes end, which does the same.
func TestRunFailures(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)
	file := filepath.Join(root, "Artist", "Album", "01 a.flac")

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{root})
		r.index.err = errFake
		stop := r.start(t)

		synctest.Wait()
		assert.Contains(t, r.log.String(), "could not rescan the music folders")

		r.index.mu.Lock()
		r.index.err, r.index.panics = nil, true
		r.index.mu.Unlock()

		r.fs.events <- fsnotify.Event{Name: file, Op: fsnotify.Write}

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Contains(t, r.log.String(), "rescan panicked")

		r.fs.events <- fsnotify.Event{Name: file, Op: fsnotify.Write}

		time.Sleep(defaultDebounce)
		synctest.Wait()
		assert.Len(t, r.index.take(), 2, "the failed startup rescan and the one after the panic")

		close(r.fs.events)
		synctest.Wait()
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false}, brief(r.statuses.last()))

		stop()
	})

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{root})
		r.watcher.open = func() (notifier, error) { return nil, errFake }
		stop := r.start(t)

		synctest.Wait()
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false}, brief(r.statuses.last()))
		assert.Contains(t, r.log.String(), "cannot watch the music folders")

		stop()
	})
}

// TestScanJob covers what one rescan asks of the indexer:
//   - every folder whole.
//   - the paths of each folder in order, with the folders the scans reported as missing.
//   - nothing for a full rescan of no folder, which would drop every track.
func TestScanJob(t *testing.T) {
	t.Parallel()

	r := newRig(nil)

	assert.Equal(t, outcome{err: nil, missing: nil}, r.watcher.scan(t.Context(), &job{paths: nil, roots: nil, full: true}))
	assert.Empty(t, r.index.take())

	r.index.lost("/b", true)

	got := r.watcher.scan(t.Context(), &job{
		paths: map[string][]string{"/b": {"/b/x"}, "/a": {"/a/y", "/a/z"}}, roots: nil, full: false,
	})
	require.NoError(t, got.err)
	assert.Equal(t, []string{"/b"}, got.missing)
	assert.Equal(t, []call{
		{root: "/a", paths: []string{"/a/y", "/a/z"}, roots: nil}, {root: "/b", paths: []string{"/b/x"}, roots: nil},
	}, r.index.take())

	r.index.err = errFake

	got = r.watcher.scan(t.Context(), &job{paths: nil, roots: []string{"/a", "/b"}, full: true})
	require.ErrorIs(t, got.err, errFake)
	assert.Equal(t, []string{"/b"}, got.missing)
}

// TestRecovered covers the watcher logging a panic it recovers from, and nothing when nothing
// panicked.
func TestRecovered(t *testing.T) {
	t.Parallel()

	r := newRig(nil)

	r.watcher.recovered(nil)
	assert.Empty(t, r.log.String())

	r.watcher.recovered("boom")
	assert.Contains(t, r.log.String(), "the music folders are no longer watched")
}
