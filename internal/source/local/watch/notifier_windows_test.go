// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openTrees opens a notifier that is closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *treeNotifier: the notifier.
func openTrees(t *testing.T) *treeNotifier {
	t.Helper()

	n, err := openFS()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, n.Close()) })

	return n
}

// await waits until a notifier reports a change, and fails the test after 5 seconds without it.
//
// Parameters:
//   - t: the test.
//   - n: the notifier.
//   - want: the change.
func await(t *testing.T, n *treeNotifier, want fsnotify.Event) {
	t.Helper()

	deadline := time.After(realTimeout)

	for {
		select {
		case got := <-n.Events():
			if got.Name == want.Name && got.Has(want.Op) {
				return
			}
		case <-n.Errors():
			// The removal of a watched folder also fails its read.
		case <-deadline:
			require.FailNow(t, "no change reported", "%s", want)
		}
	}
}

// TestTreeNotifierRename covers renaming a folder that holds others while the folder above it is
// watched, and a change in the renamed folder afterwards.
func TestTreeNotifierRename(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)
	n := openTrees(t)

	for _, dir := range []string{root, filepath.Join(root, "Artist"), filepath.Join(root, "Artist", "Album")} {
		require.NoError(t, n.Add(dir))
	}

	require.Len(t, n.trees, 1, "one handle covers the folders under the first")

	renamed := filepath.Join(root, "Renamed")
	require.NoError(t, os.Rename(filepath.Join(root, "Artist"), renamed))
	await(t, n, fsnotify.Event{Name: filepath.Join(root, "Artist"), Op: fsnotify.Rename})
	await(t, n, fsnotify.Event{Name: renamed, Op: fsnotify.Create})

	added := filepath.Join(renamed, "Album", "02 b.flac")
	require.NoError(t, os.WriteFile(added, []byte("x"), 0o600))
	await(t, n, fsnotify.Event{Name: added, Op: fsnotify.Create})
}

// TestTreeNotifierRemove covers dropping watches:
//   - a folder inside a watched one keeps the watch of the folder above.
//   - a folder that is not watched says so.
//   - a watched folder can be watched again.
//   - a folder that does not exist cannot be watched.
func TestTreeNotifierRemove(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)
	inside := filepath.Join(root, "Artist")
	n := openTrees(t)

	require.NoError(t, n.Add(root))
	require.NoError(t, n.Remove(inside))

	added := filepath.Join(inside, "a.flac")
	require.NoError(t, os.WriteFile(added, []byte("x"), 0o600))
	await(t, n, fsnotify.Event{Name: added, Op: fsnotify.Create})

	require.NoError(t, n.Remove(root), "changes nobody reads do not hold the watch up")
	require.ErrorIs(t, n.Remove(inside), fsnotify.ErrNonExistentWatch)

	require.NoError(t, n.Add(root))
	require.NoError(t, os.Remove(added))
	await(t, n, fsnotify.Event{Name: added, Op: fsnotify.Remove})

	require.ErrorIs(t, n.Add(filepath.Join(t.TempDir(), "gone")), os.ErrNotExist)
}
