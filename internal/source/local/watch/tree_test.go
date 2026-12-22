// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// dirEntry is a walk entry of a test.
type dirEntry struct {
	// name is the entry's name.
	name string
	// dir reports whether it is a folder.
	dir bool
}

// Name returns the entry's name.
//
// Returns:
//   - string: the name.
func (e dirEntry) Name() string { return e.name }

// IsDir reports whether the entry is a folder.
//
// Returns:
//   - bool: whether it is.
func (e dirEntry) IsDir() bool { return e.dir }

// Type returns the entry's type bits.
//
// Returns:
//   - fs.FileMode: the type bits.
func (e dirEntry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}

	return 0
}

// Info returns no file info, which no test reads.
//
// Returns:
//   - fs.FileInfo: always nil.
//   - error: always [fs.ErrInvalid].
func (e dirEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

// TestPassEntry covers the entries a walk that watches folders passes over, which are files,
// folders under the start that cannot be read, and hidden folders. The start's failure ends the
// walk.
func TestPassEntry(t *testing.T) {
	t.Parallel()

	start := filepath.Join("/music")

	// tests lists each entry with whether the walk passes over it and what it returns.
	tests := []struct {
		// err is what the walk returns for the entry.
		err error
		// walkErr is the walk's failure to read the entry.
		walkErr error
		// entry is what the walk comes to.
		entry dirEntry
		// name names the case.
		name string
		// path is the entry's path.
		path string
		// pass reports whether the walk passes over it.
		pass bool
	}{
		{name: "start", path: start, entry: dirEntry{name: "music", dir: true}},
		{name: "start fails", path: start, walkErr: os.ErrPermission, err: os.ErrPermission, pass: true},
		{name: "unreadable", path: filepath.Join(start, "a"), walkErr: os.ErrPermission, pass: true},
		{name: "file", path: filepath.Join(start, "a.flac"), entry: dirEntry{name: "a.flac"}, pass: true},
		{name: "hidden", path: filepath.Join(start, ".a"), entry: dirEntry{name: ".a", dir: true}, err: fs.SkipDir, pass: true},
		{name: "hidden start", path: filepath.Join("/.music"), entry: dirEntry{name: ".music", dir: true}},
		{name: "folder", path: filepath.Join(start, "a"), entry: dirEntry{name: "a", dir: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from := start
			if tt.name == "hidden start" {
				from = tt.path
			}

			pass, err := passEntry(from, tt.path, tt.entry, tt.walkErr)
			assert.Equal(t, tt.pass, pass)
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

// TestLimitReached covers the failures taken for the watch limit, wrapped or not.
func TestLimitReached(t *testing.T) {
	t.Parallel()

	assert.True(t, limitReached(fmt.Errorf("watch: %w", syscall.ENOSPC)))
	assert.True(t, limitReached(syscall.EMFILE))
	assert.False(t, limitReached(syscall.EACCES))
	assert.False(t, limitReached(nil))
}

// TestRootOf covers finding the music folder of a path. Of nested folders it is the deepest. A
// folder whose name only starts with a music folder's has none.
func TestRootOf(t *testing.T) {
	t.Parallel()

	l := newLoop(newRig(nil).watcher, nil)
	music, jazz := filepath.FromSlash("/music"), filepath.FromSlash("/music/jazz")
	l.plan.roots = []string{music, jazz}

	root, ok := l.rootOf(filepath.Join(jazz, "a.flac"))
	assert.True(t, ok)
	assert.Equal(t, jazz, root)

	root, ok = l.rootOf(filepath.Join(music, "rock"))
	assert.True(t, ok)
	assert.Equal(t, music, root)

	_, ok = l.rootOf(filepath.FromSlash("/music2/a.flac"))
	assert.False(t, ok)

	assert.True(t, within(music, music))
	assert.False(t, within(filepath.FromSlash("/musicx"), music))
}

// unmounted returns a music folder that is the empty mount point of a share not mounted yet.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the folder.
func unmounted(t *testing.T) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "nas")
	require.NoError(t, mkdir(root))

	return root
}

// mount fills the mount point of a share.
//
// Parameters:
//   - t: the test.
//   - root: the mount point.
func mount(t *testing.T, root string) {
	t.Helper()

	album := filepath.Join(root, "Artist", "Album")
	require.NoError(t, mkdir(album))
	require.NoError(t, os.WriteFile(filepath.Join(album, "01 a.flac"), []byte("x"), 0o600))
}

// TestRunMissingShare covers a share that is not mounted when gofi starts, whose empty mount point
// statfs takes for a local folder:
//   - the startup rescan finds it missing, so its watches are dropped and it is checked on a timer.
//   - a check that finds it still empty rescans nothing.
//   - once it holds files, it is taken afresh, watched as the local folder it is, and rescanned.
func TestRunMissingShare(t *testing.T) {
	t.Parallel()

	root := unmounted(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{root})
		r.index.lost(root, true)
		stop := r.start(t)

		synctest.Wait()
		assert.Equal(t, []call{{root: "", paths: nil, roots: []string{root}}}, r.index.take())
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false, Missing: true}, brief(r.statuses.last()))
		assert.Empty(t, r.fs.folders(), "the empty mount point is not watched")

		time.Sleep(minutes(15))
		synctest.Wait()
		assert.Empty(t, r.index.take(), "a check that finds the folder empty rescans nothing")

		mount(t, root)
		r.index.lost(root, false)

		time.Sleep(minutes(15))
		synctest.Wait()
		assert.Equal(t, []call{{root: root, paths: []string{root}, roots: nil}}, r.index.take())
		assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: true, Missing: false}, brief(r.statuses.last()))
		assert.Equal(t, []string{
			root, filepath.Join(root, "Artist"), filepath.Join(root, "Artist", "Album"),
		}, r.fs.folders())

		time.Sleep(minutes(30))
		synctest.Wait()
		assert.Empty(t, r.index.take(), "a watched folder is not checked on a timer")

		stop()
	})
}

// TestRunMissingNetworkShare covers a share that statfs names a network file system once it is
// mounted. It stays on the timer and is rescanned as soon as it holds files. Then it is rescanned
// at each check, whatever it holds.
func TestRunMissingNetworkShare(t *testing.T) {
	t.Parallel()

	root := unmounted(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{root})
		r.index.lost(root, true)
		stop := r.start(t)

		synctest.Wait()
		r.index.take()

		mount(t, root)
		r.index.lost(root, false)
		r.onShare(root, true)

		time.Sleep(minutes(15))
		synctest.Wait()
		assert.Equal(t, []call{{root: root, paths: []string{root}, roots: nil}}, r.index.take())
		assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false, Missing: false}, brief(r.statuses.last()))
		assert.Empty(t, r.fs.folders())

		time.Sleep(minutes(15))
		synctest.Wait()
		assert.Len(t, r.index.take(), 1, "the share is checked on the timer")

		stop()
	})
}

// TestRunMissingWatchOff covers a missing folder while watching is off, of which the card shows
// nothing, since nothing checks it until the folders are scanned again.
func TestRunMissingWatchOff(t *testing.T) {
	t.Parallel()

	root := unmounted(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig([]string{root})
		r.cfg.watch = false
		r.index.lost(root, true)
		stop := r.start(t)

		synctest.Wait()
		assert.Len(t, r.index.take(), 1, "the startup rescan")
		assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: false, Missing: false}, brief(r.statuses.last()))

		stop()
	})
}

// TestHoldsFiles covers telling an empty mount point from a mounted share. An empty folder and one
// that is not there have no files, and a folder with an entry does.
func TestHoldsFiles(t *testing.T) {
	t.Parallel()

	root := unmounted(t)
	assert.False(t, holdsFiles(root))
	assert.False(t, holdsFiles(filepath.Join(root, "gone")))

	mount(t, root)
	assert.True(t, holdsFiles(root))
}
