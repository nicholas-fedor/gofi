// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBrowse covers Albums, AlbumTracks, Artists and Tracks over the fixture
// library plus a guest-artist track that groups under its album artist.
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

	tracks, err := AlbumTracks(t.Context(), db, 0, "Massive Attack", "Mezzanine")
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

// TestTrackAt covers finding an indexed track by its path and reporting a path the index does
// not hold.
func TestTrackAt(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	all, err := Tracks(t.Context(), db)
	require.NoError(t, err)
	require.NotEmpty(t, all)

	found, err := TrackAt(t.Context(), db, all[0].Path)
	require.NoError(t, err)
	assert.Equal(t, all[0], found)

	_, err = TrackAt(t.Context(), db, filepath.Join(root, "missing.flac"))
	require.ErrorIs(t, err, ErrNoTrack)
}
