// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestInsertRows covers writing favorites of several sources at once. Each source's favorites are kept with the
// revision its own library began at. Only the favorite of an earlier library makes way for the one given.
func TestInsertRows(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, nil)

	storetest.Exec(t, lib.db, `INSERT INTO sources (id, kind, name, url, added, library_revision) VALUES
		(3, 'subsonic', 'attic', 'http://attic.example', 5, 2), (4, 'plex', 'den', 'http://den.example', 5, 0);
		INSERT INTO favorites (kind, source, ref, title, added, library_revision) VALUES
		('track', 'subsonic:3', CAST('s1' AS BLOB), 'Old', 1, 1), ('track', 'subsonic:3', CAST('s2' AS BLOB), 'Kept', 1, 2),
		('track', 'plex:4', CAST('s1' AS BLOB), 'Kept', 1, 0)`)

	favs := make([]*Favorite, 0, 4)
	for _, key := range []Key{
		TrackKey("subsonic:3", "s1"), TrackKey("subsonic:3", "s2"), TrackKey("plex:4", "s1"), TrackKey("plex:4", "s2"),
	} {
		favs = append(favs, &Favorite{Source: key.Source, Ref: key.Ref, Kind: key.Kind, Title: "New"})
	}

	var added int64

	require.NoError(t, lib.db.Write(ctx, func(tx *sql.Tx) error {
		var err error

		added, err = lib.insertRows(ctx, tx, favs)

		return err
	}))
	assert.Equal(t, int64(2), added)

	rows, err := lib.db.Read().QueryContext(ctx,
		`SELECT source || ' ' || CAST(ref AS TEXT) || ' ' || title || ' ' || library_revision FROM favorites ORDER BY source, ref`)
	require.NoError(t, err)

	defer func() { require.NoError(t, rows.Close()) }()

	var got []string

	for rows.Next() {
		var row string

		require.NoError(t, rows.Scan(&row))

		got = append(got, row)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"plex:4 s1 Kept 0", "plex:4 s2 New 0", "subsonic:3 s1 New 2", "subsonic:3 s2 Kept 2"}, got)
}
