// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// textRows returns the rows of a query of one text column, in order.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - query: the query.
//
// Returns:
//   - []string: the values.
func textRows(t *testing.T, db *store.Store, query string) []string {
	t.Helper()

	values, err := store.Rows(t.Context(), db.Read(), func(rows *sql.Rows) (string, error) {
		var value string

		return value, rows.Scan(&value)
	}, query)
	require.NoError(t, err)

	return values
}

// TestAlbumGroupsMigration covers migrating a database whose compilations are one album per artist.
//
// Each album is filed under the artist its folder gives it, and the totals, the keys, and the
// full-text index follow. What gofi keeps of a moved track points to its new album:
//   - its plays and their count.
//   - its places in the queue and in a playlist.
//   - its favorite.
//   - the favorites of the album it was in, which become one.
//
// A favorite album that another folder still has stays, and so does what belongs to a server.
func TestAlbumGroupsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_album_groups.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)

	tracks := []struct{ path, artist, albumArtist, album string }{
		{path: "/m/Hits/1", artist: "The Kinks", albumArtist: "", album: "Hits"},
		{path: "/m/Hits/2", artist: "The Searchers", albumArtist: "", album: "Hits"},
		{path: "/m/Kinks/3", artist: "The Kinks", albumArtist: "", album: "Hits"},
		{path: "/m/ATB/4", artist: "ATB", albumArtist: "", album: "Next"},
		{path: "/m/ATB/5", artist: "ATB & Topic", albumArtist: "", album: "Next"},
		{path: "/m/Happy/6", artist: "Luttrell", albumArtist: "Eric Luttrell", album: "Happy"},
		{path: "/m/Happy/7", artist: "Luttrell", albumArtist: "", album: "Happy"},
		{path: "/m/Loose/8", artist: "Blur", albumArtist: "", album: ""},
		{path: "/m/Loose/9", artist: "Oasis", albumArtist: "", album: ""},
	}
	for _, track := range tracks {
		exec(t, old, fmt.Sprintf(`INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album_artist, album,
				artist_key, album_artist_key, album_key)
			VALUES ('/m', CAST('%[1]s' AS BLOB), 1, 5, 'flac', 't', '%[2]s', '%[3]s', '%[4]s', '%[2]s key', '%[3]s key',
				'%[4]s')`, track.path, track.artist, track.albumArtist, track.album))
	}

	exec(t, old, `INSERT INTO plays (source, ref, title, artist_ref, album_ref, started, heard_ms) VALUES
		('local', CAST('/m/Hits/1' AS BLOB), 't', 'The Kinks', 'The Kinks' || char(31) || 'Hits', 1, 1),
		('local', CAST('/m/Kinks/3' AS BLOB), 't', 'The Kinks', 'The Kinks' || char(31) || 'Hits', 2, 1),
		('subsonic:1', CAST('/m/Hits/1' AS BLOB), 't', 'The Kinks', 'The Kinks' || char(31) || 'Hits', 3, 1)`)
	exec(t, old, `INSERT INTO play_counts (source, ref, plays, last, album_ref) VALUES
		('local', CAST('/m/ATB/5' AS BLOB), 4, 1, 'ATB & Topic' || char(31) || 'Next')`)
	exec(t, old, `INSERT INTO queue (seq, play_pos, source, ref, title, artist_ref, album_ref) VALUES
		(1, 1, 'local', CAST('/m/Happy/7' AS BLOB), 't', 'Luttrell', 'Luttrell' || char(31) || 'Happy')`)
	exec(t, old, `INSERT INTO playlists (id, name, name_key, created, updated) VALUES (1, 'Mix', 'mix', 1, 1)`)
	exec(t, old, `INSERT INTO playlist_entries (playlist_id, position, source, ref, title, artist_ref, album_ref, added)
		VALUES (1, 1, 'local', CAST('/m/Hits/2' AS BLOB), 't', 'The Searchers', 'The Searchers' || char(31) || 'Hits', 1)`)
	exec(t, old, `INSERT INTO favorites (id, kind, source, ref, title, artist, artist_ref, album_ref, added) VALUES
		(1, 'track', 'local', CAST('/m/Hits/2' AS BLOB), 't', 'The Searchers', 'The Searchers',
			'The Searchers' || char(31) || 'Hits', 1),
		(2, 'album', 'local', CAST('The Searchers' || char(31) || 'Hits' AS BLOB), 'Hits', 'The Searchers', '', '', 2),
		(3, 'album', 'local', CAST('The Kinks' || char(31) || 'Hits' AS BLOB), 'Hits', 'The Kinks', '', '', 3),
		(4, 'album', 'local', CAST('ATB' || char(31) || 'Next' AS BLOB), 'Next', 'ATB', '', '', 4),
		(5, 'album', 'local', CAST('ATB & Topic' || char(31) || 'Next' AS BLOB), 'Next', 'ATB & Topic', '', '', 5)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	// rows lists each query and the values it should read.
	rows := []struct {
		query string
		want  []string
	}{
		{
			query: "SELECT CAST(path AS TEXT) || ' ' || who || ', ' || who_key FROM tracks ORDER BY path",
			want: []string{
				"/m/ATB/4 ATB, ATB key", "/m/ATB/5 ATB, ATB key", "/m/Happy/6 Eric Luttrell, Eric Luttrell key",
				"/m/Happy/7 Eric Luttrell, Eric Luttrell key", "/m/Hits/1 Various Artists, Various Artists",
				"/m/Hits/2 Various Artists, Various Artists", "/m/Kinks/3 The Kinks, The Kinks key",
				"/m/Loose/8 Blur, Blur key", "/m/Loose/9 Oasis, Oasis key",
			},
		},
		{
			query: "SELECT who || ' ' || album || ' ' || tracks FROM albums WHERE album != '' ORDER BY 1",
			want:  []string{"ATB Next 2", "Eric Luttrell Happy 2", "The Kinks Hits 1", "Various Artists Hits 2"},
		},
		{
			query: "SELECT artist_ref || '|' || replace(album_ref, char(31), '/') FROM plays ORDER BY started",
			want: []string{
				"Various Artists|Various Artists/Hits", "The Kinks|The Kinks/Hits", "The Kinks|The Kinks/Hits",
			},
		},
		{query: "SELECT plays || ' ' || replace(album_ref, char(31), '/') FROM play_counts", want: []string{"4 ATB/Next"}},
		{
			query: "SELECT artist_ref || '|' || replace(album_ref, char(31), '/') FROM queue",
			want:  []string{"Eric Luttrell|Eric Luttrell/Happy"},
		},
		{
			query: "SELECT artist_ref || '|' || replace(album_ref, char(31), '/') FROM playlist_entries",
			want:  []string{"Various Artists|Various Artists/Hits"},
		},
		{
			query: `SELECT id || ' ' || artist || '|' || replace(CAST(ref AS TEXT), char(31), '/') || '|' ||
				replace(album_ref, char(31), '/') FROM favorites ORDER BY id`,
			want: []string{
				"1 The Searchers|/m/Hits/2|Various Artists/Hits", "2 Various Artists|Various Artists/Hits|Various Artists/Hits",
				"3 The Kinks|The Kinks/Hits|", "4 ATB|ATB/Next|",
			},
		},
	}

	for _, row := range rows {
		assert.Equal(t, row.want, textRows(t, db, row.query), row.query)
	}

	assert.Zero(t, differing(t, db, albumsDiffer))
	assert.Zero(t, differing(t, db, keysDiffer))
	assert.Equal(t, []int64{1, 2}, matches(t, db, "various"), "a search finds a compilation by its artist")
	exec(t, db, "INSERT INTO tracks_fts (tracks_fts) VALUES ('integrity-check')")
}
