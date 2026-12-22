// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Timing of the tests that watch real folders, which fsnotify reads on a goroutine of its own, so
// they run in real time.
const (
	// realDebounce is how long the watcher waits after a change, long enough that two files written
	// one after the other are always part of one burst.
	realDebounce = 500 * time.Millisecond
	// realTimeout is how long a test waits for a rescan.
	realTimeout = 5 * time.Second
)

// realRig is a watcher of real folders through fsnotify, with a short debounce.
type realRig struct {
	*rig

	// t is the test.
	t *testing.T
}

// newRealRig starts a watcher of root through fsnotify and waits for its startup rescan.
//
// Parameters:
//   - t: the test.
//   - root: the music folder.
//
// Returns:
//   - *realRig: the running watcher.
func newRealRig(t *testing.T, root string) *realRig {
	t.Helper()

	r := newRig([]string{root})
	r.watcher.open = func() (notifier, error) { return openFS() }
	r.watcher.debounce, r.watcher.most = realDebounce, time.Second
	r.index.seen = make(chan call, 64)

	t.Cleanup(r.start(t))

	watched := &realRig{rig: r, t: t}

	select {
	case made := <-r.index.seen:
		require.Equal(t, []string{root}, made.roots, "the startup rescan")
	case <-time.After(realTimeout):
		t.Fatal("no startup rescan")
	}

	return watched
}

// expect waits until the rescans have included each of the paths, and fails the test when they have
// not within 5 seconds.
//
// Parameters:
//   - what: what the wait is for, shown when it fails.
//   - paths: the folders to wait for.
func (r *realRig) expect(what string, paths ...string) {
	r.t.Helper()

	missing := slices.Clone(paths)
	deadline := time.After(realTimeout)

	for len(missing) > 0 {
		select {
		case made := <-r.index.seen:
			missing = slices.DeleteFunc(missing, func(path string) bool { return slices.Contains(made.paths, path) })
		case <-deadline:
			r.t.Fatalf("%s: no rescan of %q", what, missing)
		}
	}
}

// write creates or changes a file.
//
// Parameters:
//   - path: the file's path.
func (r *realRig) write(path string) {
	r.t.Helper()

	require.NoError(r.t, os.WriteFile(path, []byte("x"), 0o600))
}

// TestWatchRealFolders covers watching real folders through fsnotify:
//   - new, renamed, and removed files and folders are rescanned.
//   - two files written at once are rescanned together once the burst settles.
//   - a folder created or renamed while watched is watched under its new name, so files written
//     into it later are seen.
func TestWatchRealFolders(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)
	album := filepath.Join(root, "Artist", "Album")
	r := newRealRig(t, root)

	r.write(filepath.Join(album, "02 b.flac"))
	r.expect("a new file", filepath.Join(album, "02 b.flac"))

	r.write(filepath.Join(album, "03 c.flac"))
	r.write(filepath.Join(album, "04 d.flac"))

	select {
	case made := <-r.index.seen:
		assert.Equal(t, []string{filepath.Join(album, "03 c.flac"), filepath.Join(album, "04 d.flac")}, made.paths,
			"two files written at once are rescanned together")
	case <-time.After(realTimeout):
		t.Fatal("no rescan of the burst")
	}

	disc := filepath.Join(root, "New", "Disc 1")
	require.NoError(t, mkdir(disc))
	r.expect("a new folder", filepath.Join(root, "New"))

	r.write(filepath.Join(disc, "01 e.flac"))
	r.expect("a file in the folder under the new one", filepath.Join(disc, "01 e.flac"))

	require.NoError(t, os.Rename(filepath.Join(album, "02 b.flac"), filepath.Join(album, "05 f.flac")))
	r.expect("a renamed file", filepath.Join(album, "02 b.flac"), filepath.Join(album, "05 f.flac"))

	renamed := filepath.Join(root, "Renamed")
	require.NoError(t, os.Rename(filepath.Join(root, "Artist"), renamed))
	r.expect("a renamed folder", filepath.Join(root, "Artist"), renamed)

	r.write(filepath.Join(renamed, "Album", "06 g.flac"))
	r.expect("a file in the renamed folder", filepath.Join(renamed, "Album", "06 g.flac"))

	require.NoError(t, os.Remove(filepath.Join(renamed, "Album", "03 c.flac")))
	r.expect("a removed file", filepath.Join(renamed, "Album", "03 c.flac"))

	require.NoError(t, os.RemoveAll(filepath.Join(root, "New")))
	r.expect("a removed folder", filepath.Join(root, "New"))

	r.write(filepath.Join(root, ".hidden", "deep", "x.flac"))
	r.write(filepath.Join(renamed, "Album", "cover.jpg"))

	select {
	case made := <-r.index.seen:
		t.Fatalf("a hidden file or a file no decoder reads was rescanned: %v", made)
	case <-time.After(2 * realDebounce):
		// The watcher rescans neither file.
	}
}

// TestHidden covers the paths under a hidden name, which scans skip.
func TestHidden(t *testing.T) {
	t.Parallel()

	assert.False(t, hidden("."))
	assert.False(t, hidden(filepath.Join("Artist", "Album", "a.flac")))
	assert.True(t, hidden(filepath.Join(".cache", "a.flac")))
	assert.True(t, hidden(filepath.Join("Artist", ".a.flac.part")))
}

// TestFSNotifier covers the notifier backed by fsnotify:
//   - a watched folder reports a new file.
//   - a watch dropped twice says it is gone.
//   - closing it closes its channels.
func TestFSNotifier(t *testing.T) {
	t.Parallel()

	n, err := openFS()
	require.NoError(t, err)

	dir := t.TempDir()
	require.NoError(t, n.Add(dir))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.flac"), []byte("x"), 0o600))

	select {
	case event := <-n.Events():
		assert.Equal(t, filepath.Join(dir, "a.flac"), event.Name)
		assert.True(t, event.Has(fsnotify.Create))
	case <-time.After(5 * time.Second):
		t.Fatal("no change reported")
	}

	require.NoError(t, n.Remove(dir))
	require.ErrorIs(t, n.Remove(dir), fsnotify.ErrNonExistentWatch)
	require.NoError(t, n.Close())

	_, open := <-n.Errors()
	assert.False(t, open)
}
