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

// TestAccountKeysMigration covers migrating a version 27 database.
//
// Every key that started with the name of a server's software, such as "navidrome:3", becomes the
// account's kind and ID, such as "subsonic:3". That holds in the queue, gofi's playlists, the
// favorites, the plays, and the waiting scrobbles. Keys that already name the kind, keys of other
// sources, and the key of an account removed earlier stay as they are.
func TestAccountKeysMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 27)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO sources (id, kind, name, url, added, server)
		VALUES (3, 'subsonic', 'attic', 'https://attic.lan', 1, 'navidrome'),
			(4, 'jellyfin', 'den', 'https://den.lan', 1, 'jellyfin'),
			(5, 'subsonic', 'shed', 'https://shed.lan', 1, '');
	INSERT INTO queue (seq, play_pos, source, ref, title, from_source)
		VALUES (1, 0, 'navidrome:3', CAST('t1' AS BLOB), 'One', 'navidrome:3'),
			(2, 1, 'jellyfin:4', CAST('t2' AS BLOB), 'Two', 'gofi'),
			(3, 2, 'subsonic:5', CAST('t3' AS BLOB), 'Three', ''),
			(4, 3, 'gonic:9', CAST('t4' AS BLOB), 'Four', 'gonic:9'),
			(5, 4, 'local', CAST('/m/5' AS BLOB), 'Five', '');
	INSERT INTO playlists (id, name, name_key, created, updated) VALUES (1, 'Late', 'late', 1, 1);
	INSERT INTO playlist_entries (playlist_id, position, source, ref, title, added)
		VALUES (1, 0, 'navidrome:3', CAST('t1' AS BLOB), 'One', 1);
	INSERT INTO favorites (kind, source, ref, title, added)
		VALUES ('track', 'navidrome:3', CAST('t1' AS BLOB), 'One', 1);
	INSERT INTO plays (source, ref, title, started, heard_ms)
		VALUES ('navidrome:3', CAST('t1' AS BLOB), 'One', 1, 30000);
	INSERT INTO scrobble_queue (service, played_at, next_try)
		VALUES ('navidrome:3', 1, 1), ('listenbrainz', 1, 1)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 28)})
	require.NoError(t, err)

	defer db.Close()

	column := func(query string) []string {
		t.Helper()

		rows, queryErr := db.Read().QueryContext(ctx, query)
		require.NoError(t, queryErr)

		defer rows.Close()

		var keys []string

		for rows.Next() {
			var key string
			require.NoError(t, rows.Scan(&key))

			keys = append(keys, key)
		}

		require.NoError(t, rows.Err())

		return keys
	}

	assert.Equal(t, []string{"subsonic:3", "jellyfin:4", "subsonic:5", "gonic:9", "local"},
		column("SELECT source FROM queue ORDER BY seq"))
	assert.Equal(t, []string{"subsonic:3", "gofi", "", "gonic:9", ""}, column("SELECT from_source FROM queue ORDER BY seq"))
	assert.Equal(t, []string{"subsonic:3"}, column("SELECT source FROM playlist_entries"))
	assert.Equal(t, []string{"subsonic:3"}, column("SELECT source FROM favorites"))
	assert.Equal(t, []string{"subsonic:3"}, column("SELECT source FROM plays"))
	assert.Equal(t, []string{"listenbrainz", "subsonic:3"}, column("SELECT service FROM scrobble_queue ORDER BY service"))
	assert.Equal(t, []string{"navidrome", "jellyfin", ""}, column("SELECT server FROM sources ORDER BY id"),
		"the software stays for the sources to show")
}
