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

// TestStationIDsMigration covers migrating a version 28 database:
//   - the stations keep their IDs and details.
//   - a new station takes an ID past every ID in use, even those of the favorites of stations.
//   - a favorite whose station's ID another station took since names no station.
func TestStationIDsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 28)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO radio_stations (id, name, url, added, genre, uuid)
		VALUES (1, 'FIP', 'https://fip.example', 100, 'Eclectic', 'u-1'),
			(2, 'Reused', 'https://reused.example', 300, NULL, NULL);
	INSERT INTO favorites (kind, source, ref, title, station_added, added)
		VALUES ('station', 'radio', CAST('1' AS BLOB), 'FIP', 100, 1),
			('station', 'radio', CAST('2' AS BLOB), 'Gone', 200, 1),
			('station', 'radio', CAST('7' AS BLOB), 'Long gone', 50, 1),
			('track', 'local', CAST('/m/1' AS BLOB), 'One', 0, 1)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 29)})
	require.NoError(t, err)

	defer db.Close()

	var genre, uuid string
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT genre, uuid FROM radio_stations WHERE id = 1").
		Scan(&genre, &uuid))
	assert.Equal(t, "Eclectic", genre)
	assert.Equal(t, "u-1", uuid)

	exec(t, db, `INSERT INTO radio_stations (name, url, added) VALUES ('New', 'https://new.example', 400)`)

	var id int64
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT id FROM radio_stations WHERE name = 'New'").Scan(&id))
	assert.Equal(t, int64(8), id, "a new station takes an ID past the ones the favorites name")

	refs := map[string]string{}
	rows, err := db.Read().QueryContext(ctx, "SELECT title, CAST(ref AS TEXT) FROM favorites")
	require.NoError(t, err)

	defer rows.Close()

	for rows.Next() {
		var title, ref string
		require.NoError(t, rows.Scan(&title, &ref))

		refs[title] = ref
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]string{"FIP": "1", "Gone": "-2", "Long gone": "7", "One": "/m/1"}, refs)
}
