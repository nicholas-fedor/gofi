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

// TestPlexPartRefsMigration covers migrating a version 30 database.
//
// The rows of Plex tracks saved by their files' part keys go from the queue, gofi's playlists, the
// favorites, the plays, and the server's waiting reports. Rows of Plex rating keys, rows of other
// sources, and a Last.fm scrobble of a Plex track stay.
//
// The queue numbers its entries again in their order. Its current entry was dropped, so the next
// kept entry in play order becomes current from its start. The playlist numbers its entries again
// from 0.
func TestPlexPartRefsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 30)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO sources (id, kind, name, url, added, server)
		VALUES (2, 'plex', 'den', 'https://den.lan', 1, 'plex');
	INSERT INTO queue (seq, play_pos, source, ref, title)
		VALUES (1, 2, 'local', CAST('/m/1.flac' AS BLOB), 'One'),
			(2, 0, 'plex:2', CAST('/library/parts/330/1/file.flac' AS BLOB), 'Two'),
			(3, 3, 'plex:2', CAST('/library/parts/331/1/file.flac' AS BLOB), 'Three'),
			(4, 1, 'plex:2', CAST('332' AS BLOB), 'Four');
	INSERT INTO player_state (id, current_seq, position_ms, volume, repeat_mode, shuffle)
		VALUES (1, 2, 30000, 0.5, 0, 1);
	INSERT INTO playlists (id, name, name_key, created, updated) VALUES (1, 'Late', 'late', 1, 1);
	INSERT INTO playlist_entries (playlist_id, position, source, ref, title, added)
		VALUES (1, 0, 'plex:2', CAST('/library/parts/330/1/file.flac' AS BLOB), 'Two', 1),
			(1, 1, 'local', CAST('/m/1.flac' AS BLOB), 'One', 1),
			(1, 2, 'plex:2', CAST('332' AS BLOB), 'Four', 1);
	INSERT INTO favorites (kind, source, ref, title, added)
		VALUES ('track', 'plex:2', CAST('/library/parts/330/1/file.flac' AS BLOB), 'Two', 1),
			('album', 'plex:2', CAST('320' AS BLOB), 'Album', 1),
			('track', 'local', CAST('/library/parts/a.flac' AS BLOB), 'Local', 1);
	INSERT INTO plays (source, ref, title, started, heard_ms)
		VALUES ('plex:2', CAST('/library/parts/330/1/file.flac' AS BLOB), 'Two', 1, 30000),
			('plex:2', CAST('332' AS BLOB), 'Four', 2, 30000);
	INSERT INTO scrobble_queue (service, played_at, ref, next_try)
		VALUES ('plex:2', 1, '/library/parts/330/1/file.flac', 1), ('plex:2', 2, '332', 1),
			('lastfm', 1, '/library/parts/330/1/file.flac', 1)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 31)})
	require.NoError(t, err)

	defer db.Close()

	assert.Equal(t, []string{"1|2|local|/m/1.flac", "2|1|plex:2|332"},
		texts(t, db, "SELECT seq || '|' || play_pos || '|' || source || '|' || CAST(ref AS TEXT) FROM queue ORDER BY seq"))
	assert.Equal(t, []string{"2|0"}, texts(t, db, "SELECT current_seq || '|' || position_ms FROM player_state"))
	assert.Equal(t, []string{"0|/m/1.flac", "1|332"},
		texts(t, db, "SELECT position || '|' || CAST(ref AS TEXT) FROM playlist_entries ORDER BY position"))
	assert.Equal(t, []string{"320", "/library/parts/a.flac"},
		texts(t, db, "SELECT CAST(ref AS TEXT) FROM favorites ORDER BY id"))
	assert.Equal(t, []string{"332"}, texts(t, db, "SELECT CAST(ref AS TEXT) FROM plays"))
	assert.Equal(t, []string{"plex:2|332", "lastfm|/library/parts/330/1/file.flac"},
		texts(t, db, "SELECT service || '|' || ref FROM scrobble_queue ORDER BY id"))
}

// texts returns the first column of every row a query returns, in order.
//
// Parameters:
//   - t: the test.
//   - db: the store.
//   - query: the query.
//
// Returns:
//   - []string: the values.
func texts(t *testing.T, db *store.Store, query string) []string {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(), query)
	require.NoError(t, err)

	defer rows.Close()

	var values []string

	for rows.Next() {
		var value string
		require.NoError(t, rows.Scan(&value))

		values = append(values, value)
	}

	require.NoError(t, rows.Err())

	return values
}
