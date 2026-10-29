// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// unmounted returns a music folder that is the empty mount point of a share not mounted yet.
func unmounted(t *testing.T) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "nas")
	require.NoError(t, mkdir(root))

	return root
}

// mount fills the mount point of a share, as mounting the share does.
func mount(t *testing.T, root string) {
	t.Helper()

	album := filepath.Join(root, "Artist", "Album")
	require.NoError(t, mkdir(album))
	require.NoError(t, os.WriteFile(filepath.Join(album, "01 a.flac"), []byte("x"), 0o600))
}

// TestRunMissingShare covers a share that is not mounted when gofi starts, whose empty mount
// point statfs takes for a local folder:
//   - the startup rescan finds it missing, so its watches are dropped and it is checked on a
//     timer.
//   - a check that finds it still empty rescans nothing.
//   - once it holds files, it is taken afresh, watched as the local folder it is and rescanned.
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
// mounted. It stays on the timer and is rescanned as soon as it holds files. Then it is
// rescanned at each check, whatever it holds.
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

// TestRunMissingWatchOff covers a missing folder while watching is off: the card shows nothing
// of it, since nothing checks it until the folders are scanned again.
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

// TestHoldsFiles covers telling an empty mount point from a mounted share: an empty folder and
// one that is not there hold nothing, and a folder with an entry holds files.
func TestHoldsFiles(t *testing.T) {
	t.Parallel()

	root := unmounted(t)
	assert.False(t, holdsFiles(root))
	assert.False(t, holdsFiles(filepath.Join(root, "gone")))

	mount(t, root)
	assert.True(t, holdsFiles(root))
}
