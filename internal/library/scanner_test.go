// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// fixtureDuration is the length of every fixture track.
const fixtureDuration = 250 * time.Millisecond

// trackCount returns the number of rows in the tracks table.
func trackCount(t *testing.T, db *store.Store) int {
	t.Helper()

	var n int
	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		"SELECT count(*) FROM tracks").Scan(&n))

	return n
}

// byTitle returns the one indexed track with the given title and fails the test
// unless exactly one matches.
func byTitle(t *testing.T, db *store.Store, title string) Track {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(),
		"SELECT "+trackColumns+" FROM tracks t WHERE t.title = ?", title)
	require.NoError(t, err)

	tracks, err := collectTracks(rows)
	require.NoError(t, err)
	require.Len(t, tracks, 1, title)

	return tracks[0]
}

// TestScanReadsTags covers a first scan of the fixture tree: the added and failed
// counts, the error for the broken file, and the tags and durations read from flac,
// mp3, ogg and untagged wav files.
func TestScanReadsTags(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	res := scan(t, db, root)
	assert.Equal(t, 4, res.Added, "flac, mp3, ogg and wav")
	assert.Equal(t, 1, res.Failed, "the broken flac")
	require.Len(t, res.Errors, 1)
	assert.Contains(t, res.Errors[0].Error(), "broken.flac")
	assert.Empty(t, res.Missing)

	angel := byTitle(t, db, "Angel")
	assert.Equal(t, filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac"), angel.Path)
	assert.Equal(t, root, angel.Root)
	assert.Equal(t, "Massive Attack", angel.Artist)
	assert.Equal(t, "Massive Attack", angel.AlbumArtist)
	assert.Equal(t, "Mezzanine", angel.Album)
	assert.Equal(t, "Trip Hop", angel.Genre)
	assert.Equal(t, 1, angel.TrackNo)
	assert.Equal(t, 1, angel.DiscNo)
	assert.Equal(t, 1998, angel.Year)
	assert.Equal(t, "flac", angel.Codec)
	assert.Equal(t, fixtureDuration, angel.Duration)

	teardrop := byTitle(t, db, "Teardrop")
	assert.Equal(t, 3, teardrop.TrackNo)
	assert.InDelta(t, fixtureDuration, teardrop.Duration, float64(100*time.Millisecond),
		"mp3 keeps encoder padding")

	joga := byTitle(t, db, "Jóga")
	assert.Equal(t, "Björk", joga.Artist)
	assert.Equal(t, 2, joga.TrackNo)

	wav := byTitle(t, db, "untagged demo")
	assert.Empty(t, wav.Artist, "a wav without tags is titled by its file name")
	assert.Equal(t, fixtureDuration, wav.Duration)
}

// TestRescanIsIncremental covers a rescan that skips unchanged files, re-reads a
// file whose modification time moved, and removes a deleted file.
func TestRescanIsIncremental(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	res := scan(t, db, root)
	assert.Equal(t, Result{Unchanged: 4, Failed: 1, Errors: res.Errors}, res)

	angel := filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac")
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(angel, later, later))
	require.NoError(t, os.Remove(filepath.Join(root, "Massive Attack", "Mezzanine",
		"03 Teardrop.mp3")))

	res = scan(t, db, root)
	assert.Equal(t, 1, res.Updated)
	assert.Equal(t, 1, res.Removed)
	assert.Equal(t, 2, res.Unchanged)
	assert.Equal(t, 3, trackCount(t, db))
}

// TestMissingRootKeepsTracks covers a root that disappears, as when a drive is
// unmounted: it is reported missing and its tracks stay in the library.
func TestMissingRootKeepsTracks(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	unmounted := root + "-unmounted"
	require.NoError(t, os.Rename(root, unmounted))

	res := scan(t, db, root)
	assert.Equal(t, []string{root}, res.Missing)
	assert.Zero(t, res.Removed)
	assert.Equal(t, 4, trackCount(t, db), "an unmounted drive does not empty the library")
}

// TestUnreadableSubfolderBlocksPruning covers a subfolder the scanner cannot read:
// the failure is counted and the tracks it hides are not pruned.
func TestUnreadableSubfolderBlocksPruning(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}

	db, root := newLibrary(t)
	scan(t, db, root)

	locked := filepath.Join(root, "Massive Attack")
	require.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	res := scan(t, db, root)
	assert.Positive(t, res.Failed)
	assert.Zero(t, res.Removed, "files hidden by an error are not removed")
	assert.Equal(t, 4, trackCount(t, db))
}

// TestRemovedRootIsDropped covers scanning a different set of roots, which drops
// the tracks of roots no longer configured, including scanning with no roots.
func TestRemovedRootIsDropped(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	other := t.TempDir()

	res := scan(t, db, other)
	assert.Equal(t, 4, res.Removed)
	assert.Zero(t, trackCount(t, db))

	scan(t, db, root)

	res = scan(t, db)
	assert.Equal(t, 4, res.Removed, "no folders means no tracks")
}

// TestScanCanceled covers a scan whose context is already canceled, which returns
// [context.Canceled].
func TestScanCanceled(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewScanner(db).Scan(ctx, []string{root})
	require.ErrorIs(t, err, context.Canceled)
}
