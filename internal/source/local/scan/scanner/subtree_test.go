// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// copyFile copies a fixture file to a new path, creating its folder.
//
// Parameters:
//   - t: the test.
//   - from: the fixture file.
//   - to: the new path.
func copyFile(t *testing.T, from, to string) {
	t.Helper()

	data, err := os.ReadFile(from)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(to), 0o700))
	require.NoError(t, os.WriteFile(to, data, 0o600))
}

// indexedPaths returns the path of each indexed track, in order.
//
// Parameters:
//   - t: the test.
//   - tracks: the tracks.
//
// Returns:
//   - []string: the paths.
func indexedPaths(t *testing.T, tracks []local.Track) []string {
	t.Helper()

	paths := make([]string, 0, len(tracks))
	for i := range tracks {
		paths = append(paths, tracks[i].Path)
	}

	return paths
}

// TestScanDirsAddsAndRemoves covers a subtree scan of the paths a watch saw change:
//   - a new album folder is indexed under the music folder.
//   - a new file alone is indexed.
//   - a folder that is gone loses every track under it.
//   - a file that is gone loses its track.
//   - the tracks outside the scanned paths are kept.
func TestScanDirsAddsAndRemoves(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	angel := filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac")
	album := filepath.Join(root, "Portishead", "Dummy")
	copyFile(t, angel, filepath.Join(album, "01 Mysterons.flac"))

	res, err := New(db).ScanDirs(t.Context(), root, []string{filepath.Join(root, "Portishead")})
	require.NoError(t, err)
	assert.Equal(t, source.ScanResult{Errors: nil, Missing: nil, Added: 1, Updated: 0, Removed: 0, Unchanged: 0, Failed: 0}, res)

	track := filepath.Join(album, "02 Sour Times.flac")
	copyFile(t, angel, track)

	res, err = New(db).ScanDirs(t.Context(), root, []string{track})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added, "a file alone is indexed")
	assert.Zero(t, res.Unchanged, "the other files of its folder are not walked")

	require.NoError(t, os.Remove(track))
	require.NoError(t, os.RemoveAll(filepath.Join(root, "Björk")))

	res, err = New(db).ScanDirs(t.Context(), root, []string{track, filepath.Join(root, "Björk")})
	require.NoError(t, err)
	assert.Equal(t, 2, res.Removed, "the removed file and the track of the removed folder")

	assert.Equal(t, []string{
		filepath.Join(root, "Loose", "untagged demo.wav"),
		angel,
		filepath.Join(root, "Massive Attack", "Mezzanine", "03 Teardrop.mp3"),
		filepath.Join(album, "01 Mysterons.flac"),
	}, indexedPaths(t, indexedTracks(t, db)))

	for _, track := range indexedTracks(t, db) {
		assert.Equal(t, root, track.Root, "a subtree scan records the music folder as the root")
	}
}

// TestScanDirsKeepsOtherFolders covers the folders a subtree scan leaves alone:
//   - the tracks of another music folder.
//   - a folder whose name only starts with the scanned one's.
//   - a music folder that cannot be opened, whose tracks are kept, so an unmounted drive does not
//     empty the library.
func TestScanDirsKeepsOtherFolders(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	other := filepath.Join(filepath.Dir(root), "other")
	copyFile(t, filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac"), filepath.Join(other, "a.flac"))

	sibling := filepath.Join(root, "Massive Attack2")
	copyFile(t, filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac"), filepath.Join(sibling, "b.flac"))

	scan(t, db, root, other)

	before := len(indexedTracks(t, db))

	require.NoError(t, os.RemoveAll(filepath.Join(root, "Massive Attack")))

	res, err := New(db).ScanDirs(t.Context(), root, []string{filepath.Join(root, "Massive Attack")})
	require.NoError(t, err)
	assert.Equal(t, 2, res.Removed, "Angel and Teardrop")
	assert.Len(t, indexedTracks(t, db), before-2, "Massive Attack2 and the other folder keep their tracks")

	gone := filepath.Join(t.TempDir(), "unmounted")

	res, err = New(db).ScanDirs(t.Context(), gone, []string{filepath.Join(gone, "x")})
	require.NoError(t, err)
	assert.Equal(t, []string{gone}, res.Missing)
}

// TestEmptyRootKeepsTracks covers a root that is empty. It is reported missing and its tracks are
// kept, through a full scan and a subtree scan of the root alike. An empty root without indexed
// tracks under it is not reported missing.
func TestEmptyRootKeepsTracks(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	entries, err := os.ReadDir(root)
	require.NoError(t, err)

	for _, entry := range entries {
		require.NoError(t, os.RemoveAll(filepath.Join(root, entry.Name())))
	}

	res := scan(t, db, root)
	assert.Equal(t, []string{root}, res.Missing)
	assert.Equal(t, 4, trackCount(t, db), "an unmounted share does not empty the library")

	res, err = New(db).ScanDirs(t.Context(), root, []string{root})
	require.NoError(t, err)
	assert.Equal(t, []string{root}, res.Missing)
	assert.Equal(t, 4, trackCount(t, db))

	empty := t.TempDir()

	res = scan(t, db, empty)
	assert.Empty(t, res.Missing, "a new folder holds nothing yet")
}

// TestScanDirsWholeFolder covers a subtree scan of the music folder itself, which walks it whole
// and finds every file unchanged. It also covers a canceled scan, which fails.
func TestScanDirsWholeFolder(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	res, err := New(db).ScanDirs(t.Context(), root, []string{filepath.Join(root, "Loose"), root})
	require.NoError(t, err)
	assert.Equal(t, 4, res.Unchanged)
	assert.Equal(t, 1, res.Failed, "the broken file is read again, as a full scan reads it")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = New(db).ScanDirs(ctx, root, []string{root})
	require.ErrorIs(t, err, context.Canceled)
}

// TestSubtrees covers where the walks of a subtree scan start:
//   - relative paths with forward slashes, in order.
//   - the music folder itself covering every other path.
//   - paths inside another left out.
//   - paths outside the folder or under a hidden name dropped, since no scan indexes them.
func TestSubtrees(t *testing.T) {
	t.Parallel()

	root := filepath.Join(string(filepath.Separator)+"music", "lib")
	in := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }

	// tests lists each set of paths with the starts it gives.
	tests := []struct {
		// name names the case.
		name string
		// paths are the paths that changed.
		paths []string
		// want are the starts.
		want []string
	}{
		{name: "none", paths: nil, want: nil},
		{name: "root", paths: []string{in("a"), root}, want: []string{"."}},
		{
			name:  "nested",
			paths: []string{in("b", "c", "d.flac"), in("a b"), in("b", "c"), in("b"), in("a", "x")},
			want:  []string{"a b", "a/x", "b"},
		},
		{name: "outside", paths: []string{filepath.Join(root+"2", "a"), filepath.Dir(root)}, want: nil},
		{name: "hidden", paths: []string{in(".cache", "a.flac"), in("a", ".b"), in("c")}, want: []string{"c"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, subtrees(root, tt.paths))
		})
	}
}

// TestWalkFailedStart covers a walk whose start inside the music folder is gone, which ends having
// seen nothing so its tracks are pruned. It also covers a music folder that cannot be walked, which
// fails the scan.
func TestWalkFailedStart(t *testing.T) {
	t.Parallel()

	walk := newWalker("/music", heldEntries(t, "/music", nil), make(chan job), func(string) bool { return true }, func() {})
	walk.start = "gone"

	require.NoError(t, walk.walkFailed("gone", os.ErrNotExist))
	assert.False(t, walk.incomplete)

	require.ErrorIs(t, walk.walkFailed("gone", os.ErrPermission), os.ErrPermission)

	walk.start = "."
	require.ErrorIs(t, walk.walkFailed(".", os.ErrNotExist), os.ErrNotExist)
}
