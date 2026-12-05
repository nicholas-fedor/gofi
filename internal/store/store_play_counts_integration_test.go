// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestPlayCountsMigration covers migrating a version 35 database. Each item's count starts from the
// plays the history kept of it, with the start of its newest play as its last. Plays that keep no
// ref, such as those of a station the user did not add, count for no item. The plays stay as they
// were.
func TestPlayCountsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 35)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO plays (source, ref, title, started, heard_ms) VALUES
		('local', CAST('/m/1' AS BLOB), 'One', 100, 30000),
		('local', CAST('/m/2' AS BLOB), 'Two', 200, 30000),
		('local', CAST('/m/1' AS BLOB), 'One', 300, 30000),
		('subsonic:3', CAST('/m/1' AS BLOB), 'Same ref', 250, 30000),
		('radio', CAST('4' AS BLOB), 'FIP', 150, 30000),
		('radio', X'', 'Stranger', 400, 30000),
		('radio', X'', 'Stranger', 500, 30000)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 36)})
	require.NoError(t, err)

	defer db.Close()

	// count is one item's count, as the migration seeds it.
	type count struct {
		// source and ref name the item.
		source, ref string
		// plays and last are its count and its last play's start.
		plays, last int64
	}

	rows, err := db.Read().QueryContext(ctx,
		`SELECT source, CAST(ref AS TEXT), plays, last FROM play_counts ORDER BY source, ref`)
	require.NoError(t, err)

	defer rows.Close()

	var got []count

	for rows.Next() {
		var row count
		require.NoError(t, rows.Scan(&row.source, &row.ref, &row.plays, &row.last))

		got = append(got, row)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []count{
		{source: "local", ref: "/m/1", plays: 2, last: 300},
		{source: "local", ref: "/m/2", plays: 1, last: 200},
		{source: "radio", ref: "4", plays: 1, last: 150},
		{source: "subsonic:3", ref: "/m/1", plays: 1, last: 250},
	}, got)

	var plays int
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT count(*) FROM plays`).Scan(&plays))
	assert.Equal(t, 7, plays, "the plays stay")
}

// TestPlayCountsAlbumMigration covers migrating a version 36 database. Each count takes the album of
// the newest play the history kept of its item. A count whose plays are gone, or whose plays keep no
// album, takes the empty album.
func TestPlayCountsAlbumMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 36)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO plays (source, ref, title, album_ref, started, heard_ms) VALUES
		('local', CAST('/m/1' AS BLOB), 'One', 'old album', 100, 30000),
		('local', CAST('/m/1' AS BLOB), 'One', 'new album', 300, 30000),
		('local', CAST('/m/2' AS BLOB), 'Two', '', 200, 30000)`)
	exec(t, old, `INSERT INTO play_counts (source, ref, plays, last) VALUES
		('local', CAST('/m/1' AS BLOB), 2, 300),
		('local', CAST('/m/2' AS BLOB), 1, 200),
		('local', CAST('/m/3' AS BLOB), 4, 50)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 37)})
	require.NoError(t, err)

	defer db.Close()

	rows, err := db.Read().QueryContext(ctx,
		`SELECT CAST(ref AS TEXT), album_ref FROM play_counts ORDER BY ref`)
	require.NoError(t, err)

	defer rows.Close()

	got := map[string]string{}

	for rows.Next() {
		var ref, album string
		require.NoError(t, rows.Scan(&ref, &album))

		got[ref] = album
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]string{"/m/1": "new album", "/m/2": "", "/m/3": ""}, got)
}
