// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// albumsDiffer counts the rows in which the albums table and a grouping of the tracks differ,
// either way.
const albumsDiffer = `
	WITH grouped AS (
		SELECT CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END, t.album,
			MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
		FROM tracks t GROUP BY 1, 2
	)
	SELECT (SELECT COUNT(*) FROM (SELECT * FROM albums EXCEPT SELECT * FROM grouped)) +
		(SELECT COUNT(*) FROM (SELECT * FROM grouped EXCEPT SELECT * FROM albums))`

// differing returns how many rows of the albums table differ from a grouping of the tracks.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - int: the rows that differ, either way.
func differing(t *testing.T, db *store.Store) int {
	t.Helper()

	var count int
	require.NoError(t, db.Read().QueryRowContext(t.Context(), albumsDiffer).Scan(&count))

	return count
}

// TestAlbumsFollowTracks covers the albums table staying a grouping of the tracks through random
// inserts, deletes and updates. The updates are touches, tag changes that keep a track in its
// album and raise its values, and ones that lower them or move it to another album or artist.
func TestAlbumsFollowTracks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)

	defer db.Close()

	rng := rand.New(rand.NewPCG(1, 2))
	pick := func(of ...string) string { return of[rng.IntN(len(of))] }

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		for i := range 3000 {
			var stmt string

			args := []any{
				pick("A", "B", "C"), pick("", "", "A", "D"), pick("X", "Y", "Z", ""), rng.IntN(5) + 2000,
				rng.IntN(300_000), pick("Rock", "Jazz", ""), rng.Int64N(1_000),
			}

			switch op := rng.IntN(10); {
			case op < 5 || i < 50:
				stmt = `INSERT INTO tracks (artist, album_artist, album, year, duration_ms, genre, mtime, root, path, size, codec,
					title) VALUES (?, ?, ?, ?, ?, ?, ?, '/m', CAST(? AS BLOB), 1, 'flac', 't')`
				args = append(args, fmt.Sprintf("/m/%d.flac", i))
			case op < 7:
				stmt = `DELETE FROM tracks WHERE id = (SELECT id FROM tracks ORDER BY random() LIMIT 1)
					AND ? IS NOT NULL AND ? IS NOT NULL AND ? IS NOT NULL AND ? IS NOT NULL AND ? IS NOT NULL
					AND ? IS NOT NULL AND ? IS NOT NULL`
			case op < 9:
				// Moves, lowers and raises, as a change of tags does.
				stmt = `UPDATE tracks SET artist = ?, album_artist = ?, album = ?, year = ?, duration_ms = ?, genre = ?,
					mtime = ? WHERE id = (SELECT id FROM tracks ORDER BY random() LIMIT 1)`
			case op < 10 && rng.IntN(2) == 0:
				// A touch moves the change time on and changes nothing else.
				stmt = `UPDATE tracks SET mtime = mtime + 1 + 0 * (? || ? || ? || ? || ? || ? || ?)
					WHERE id = (SELECT id FROM tracks ORDER BY random() LIMIT 1)`
			default:
				// A change of tags that keeps the track in its album. Its length changes and nothing
				// drops.
				stmt = `UPDATE tracks SET duration_ms = ?5, year = max(year, ?4), genre = max(genre, ?6),
					mtime = mtime + ?7 + 0 * (?1 || ?2 || ?3) WHERE id = (SELECT id FROM tracks ORDER BY random() LIMIT 1)`
			}

			_, err := tx.ExecContext(ctx, stmt, args...)
			if err != nil {
				return err
			}
		}

		return nil
	}))

	assert.Zero(t, differing(t, db))
}

// TestAlbumsMigration covers migrating a version 26 database. The albums table starts out as a
// grouping of the tracks that were in the database.
func TestAlbumsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 26)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album_artist, album, year, duration_ms, genre)
		VALUES ('/m', CAST('/m/1' AS BLOB), 1, 5, 'flac', 'a', 'A', '', 'X', 2001, 100, 'Rock'),
			('/m', CAST('/m/2' AS BLOB), 1, 9, 'flac', 'b', 'B', 'A', 'X', 1999, 200, ''),
			('/m', CAST('/m/3' AS BLOB), 1, 1, 'flac', 'c', 'C', '', '', 0, 300, 'Jazz')`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 27)})
	require.NoError(t, err)

	defer db.Close()

	assert.Zero(t, differing(t, db))

	var tracks, duration int
	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT tracks, duration_ms FROM albums WHERE who = 'A' AND album = 'X'").Scan(&tracks, &duration))
	assert.Equal(t, 2, tracks)
	assert.Equal(t, 300, duration)
}
