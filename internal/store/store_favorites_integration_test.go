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

// TestFavoritesHistoryMigration covers migrating a database from the version before the favorites
// and the history:
//   - the old database is backed up and keeps its rows.
//   - both tables arrive with their columns and defaults.
//   - a favorite is held once per kind, source, and ref.
//   - a kind other than track, album, artist, and station is refused.
func TestFavoritesHistoryMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_favorites_history.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO playlists (name, name_key, created, updated) VALUES ('Road Trip', 'road trip', 1, 1)`)
	require.NoError(t, old.Close())

	// Later migrations stay out, so the migration under test is the last one applied.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var schema, playlists int
	require.NoError(t, db.Read().QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema))
	assert.Equal(t, version, schema)
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT count(*) FROM playlists").Scan(&playlists))
	assert.Equal(t, 1, playlists, "the rows from before stay")

	backups, err := filepath.Glob(file + fmt.Sprintf(".v%d-*.bak", version-1))
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the database is backed up before migrating")

	assert.Equal(t, []string{
		"id", "kind", "source", "ref", "title", "artist", "album", "album_ref", "year", "duration_ms",
		"station_added", "added",
	}, columns(t, db, "favorites"))
	assert.Equal(t, []string{
		"id", "source", "ref", "title", "artist", "album", "album_ref", "year", "duration_ms", "stream_title",
		"started", "heard_ms",
	}, columns(t, db, "plays"))

	exec(t, db, `
		INSERT INTO favorites (kind, source, ref, title, added) VALUES ('track', 'local', X'2F612E666C6163', 'A', 1);
		INSERT INTO plays (source, ref, title, started, heard_ms) VALUES ('radio', X'', 'Groove Salad', 1, 30000)`)

	var (
		artist string
		year   int
		stream string
	)

	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT artist, year FROM favorites`).Scan(&artist, &year))
	assert.Empty(t, artist)
	assert.Zero(t, year)
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT stream_title FROM plays`).Scan(&stream))
	assert.Empty(t, stream)

	refused := func(statement, why string) {
		failed := db.Write(ctx, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, statement)

			return execErr
		})
		require.Error(t, failed, why)
	}

	refused(`INSERT INTO favorites (kind, source, ref, title, added) VALUES ('track', 'local', X'2F612E666C6163', 'B', 2)`,
		"a favorite is held once per kind, source and ref")
	refused(`INSERT INTO favorites (kind, source, ref, title, added) VALUES ('playlist', 'gofi', X'31', 'C', 2)`,
		"a kind other than the four is refused")
}
