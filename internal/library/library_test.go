// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"database/sql"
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

// newLibrary copies the fixture tree to a temporary folder and opens an empty store.
func newLibrary(t *testing.T) (*store.Store, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "music"))))

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db, root
}

func scan(t *testing.T, db *store.Store, roots ...string) Result {
	t.Helper()

	res, err := NewScanner(db).Scan(t.Context(), roots)
	require.NoError(t, err)

	return res
}

func trackCount(t *testing.T, db *store.Store) int {
	t.Helper()

	var n int
	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		"SELECT count(*) FROM tracks").Scan(&n))

	return n
}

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

func TestScanCanceled(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewScanner(db).Scan(ctx, []string{root})
	require.ErrorIs(t, err, context.Canceled)
}

func TestSearch(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO tracks
			(root, path, size, mtime, codec, title, artist, album)
			VALUES (?, ?, 1, 1, 'flac', '夜に駆ける', 'YOASOBI', 'THE BOOK')`,
			root, []byte(filepath.Join(root, "yoru.flac")))

		return err
	}))

	tests := []struct {
		query string
		want  []string
	}{
		{query: "bjork", want: []string{"Jóga"}},
		{query: "joga", want: []string{"Jóga"}},
		{query: "mezz", want: []string{"Angel", "Teardrop"}},
		{query: "massive tear", want: []string{"Teardrop"}},
		{query: "trip", want: []string{"Angel", "Teardrop"}},
		{query: "夜に", want: []string{"夜に駆ける"}},
		{query: "駆け yoasobi", want: []string{"夜に駆ける"}},
		{query: `"angel`, want: []string{"Angel"}},
		{query: "50%", want: nil},
		{query: "nothing matches", want: nil},
		{query: "   ", want: nil},
	}

	for _, tt := range tests {
		tracks, err := Search(t.Context(), db, tt.query, 10)
		require.NoError(t, err, tt.query)

		var titles []string
		for _, track := range tracks {
			titles = append(titles, track.Title)
		}

		assert.ElementsMatch(t, tt.want, titles, tt.query)
	}

	tracks, err := Search(t.Context(), db, "mezz", 1)
	require.NoError(t, err)
	assert.Len(t, tracks, 1, "limit")
}

func TestLeadingNumber(t *testing.T) {
	t.Parallel()

	tests := map[any]int{
		"3":       3,
		"3/11":    3,
		" 07 / 9": 7,
		"/11":     0,
		"x":       0,
		"-2":      0,
		5:         0,
		nil:       0,
	}

	for raw, want := range tests {
		assert.Equal(t, want, leadingNumber(raw), "%v", raw)
	}
}

func TestBrowse(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	// A second Mezzanine track by a guest artist still groups under the album artist.
	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO tracks
			(root, path, size, mtime, codec, title, artist, album, album_artist, disc_no, track_no,
			 duration_ms)
			VALUES (?, ?, 1, 9e18, 'flac', 'Black Milk', 'Massive Attack feat. Liz Fraser',
			 'Mezzanine', 'Massive Attack', 1, 2, 1000)`,
			root, []byte(filepath.Join(root, "black-milk.flac")))

		return err
	}))

	albums, err := Albums(t.Context(), db)
	require.NoError(t, err)
	require.Len(t, albums, 2, "the untagged wav has no album")
	assert.Equal(t, "Massive Attack", albums[0].Artist, "the newest album comes first")
	assert.Equal(t, "Mezzanine", albums[0].Title)
	assert.Equal(t, 3, albums[0].Tracks)
	assert.Equal(t, 1998, albums[0].Year)
	assert.Equal(t, "Björk", albums[1].Artist)

	tracks, err := AlbumTracks(t.Context(), db, "Massive Attack", "Mezzanine")
	require.NoError(t, err)

	titles := make([]string, 0, len(tracks))
	for _, track := range tracks {
		titles = append(titles, track.Title)
	}

	assert.Equal(t, []string{"Angel", "Black Milk", "Teardrop"}, titles, "track number order")

	artists, err := Artists(t.Context(), db)
	require.NoError(t, err)
	require.Len(t, artists, 3)
	assert.Equal(
		t,
		Artist{Name: "", Albums: 0, Tracks: 1},
		artists[0],
		"untagged tracks group first",
	)
	assert.Equal(t, Artist{Name: "Björk", Albums: 1, Tracks: 1}, artists[1])
	assert.Equal(t, Artist{Name: "Massive Attack", Albums: 1, Tracks: 3}, artists[2])

	all, err := Tracks(t.Context(), db)
	require.NoError(t, err)
	assert.Len(t, all, 5)
	assert.Equal(t, "untagged demo", all[0].Title)
}
