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

// TestPlaylistsMigration covers migrating a database from the version before gofi's own playlists:
//   - the old database is backed up and keeps its rows.
//   - the playlists and their entries arrive with the queue's columns and defaults.
//   - the IDs of deleted playlists are never given again.
//   - a name key is taken once, and a position is held once per playlist.
//   - deleting a playlist deletes its entries.
func TestPlaylistsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_gofi_playlists.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO podcasts (id, feed_url, title, added) VALUES (1, 'https://feeds.example/a', 'A', 1)`)
	require.NoError(t, old.Close())

	// Later migrations stay out, so the migration under test is the last one applied.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var schema, podcasts int
	require.NoError(t, db.Read().QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema))
	assert.Equal(t, version, schema)
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT count(*) FROM podcasts").Scan(&podcasts))
	assert.Equal(t, 1, podcasts, "the rows from before stay")

	backups, err := filepath.Glob(file + fmt.Sprintf(".v%d-*.bak", version-1))
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the database is backed up before migrating")

	assert.Equal(t, []string{"id", "name", "name_key", "created", "updated"}, columns(t, db, "playlists"))
	assert.Equal(t, []string{
		"id", "playlist_id", "position", "source", "ref", "title", "artist", "album", "album_ref", "year",
		"duration_ms", "codec", "bit_depth", "sample_rate", "bitrate", "disc", "track_number", "track_count",
		"track_gain", "track_peak", "album_gain", "album_peak", "added",
	}, columns(t, db, "playlist_entries"))

	exec(t, db, `
		INSERT INTO playlists (name, name_key, created, updated) VALUES ('Road Trip', 'road trip', 1, 1);
		INSERT INTO playlist_entries (playlist_id, position, source, ref, title, added)
			VALUES (1, 0, 'local', X'2F612E666C6163', 'A', 1)`)

	var (
		artist string
		gain   sql.NullFloat64
		disc   int
	)

	require.NoError(t, db.Read().QueryRowContext(ctx,
		`SELECT artist, track_gain, disc FROM playlist_entries WHERE position = 0`).Scan(&artist, &gain, &disc))
	assert.Empty(t, artist)
	assert.False(t, gain.Valid, "an unknown gain is NULL")
	assert.Zero(t, disc)

	refused := func(statement, why string) {
		failed := db.Write(ctx, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, statement)

			return execErr
		})
		require.Error(t, failed, why)
	}

	refused(`INSERT INTO playlists (name, name_key, created, updated) VALUES ('ROAD TRIP', 'road trip', 1, 1)`,
		"a name key is taken once")
	refused(`INSERT INTO playlist_entries (playlist_id, position, source, ref, title, added)
		VALUES (1, 0, 'local', X'2F62', 'B', 1)`, "a position is held once per playlist")
	refused(`INSERT INTO playlist_entries (playlist_id, position, source, ref, title, added)
		VALUES (9, 0, 'local', X'2F62', 'B', 1)`, "an entry belongs to a playlist there is")

	exec(t, db, `DELETE FROM playlists WHERE id = 1;
		INSERT INTO playlists (name, name_key, created, updated) VALUES ('Again', 'again', 1, 1)`)

	var left, id int
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT count(*) FROM playlist_entries`).Scan(&left))
	assert.Zero(t, left, "deleting a playlist deletes its entries")
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT id FROM playlists`).Scan(&id))
	assert.Equal(t, 2, id, "a deleted playlist's ID is not given again")
}
