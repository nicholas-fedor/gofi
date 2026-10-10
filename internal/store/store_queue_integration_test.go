// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// queueAlbumRefVersion is the schema version of the migration that adds the queue's album refs.
const queueAlbumRefVersion = 15

// TestQueueAlbumRefMigration covers migrating a version 14 database with a queue: the old
// database is backed up, the queue gains the album_ref column after its own, an entry queued
// before reads with no album ref, and an entry queued after keeps its ref.
func TestQueueAlbumRefMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, queueAlbumRefVersion-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO queue (seq, play_pos, source, ref, title, artist, album, year, duration_ms, codec,
			bit_depth, sample_rate, bitrate)
		VALUES (1, 0, 'local', CAST('/music/teardrop.flac' AS BLOB), 'Teardrop', 'Massive Attack', 'Mezzanine',
			1998, 329000, 'FLAC', 16, 44100, 0)`)
	require.NoError(t, old.Close())

	// Later migrations stay out, so the migration under test is the last one applied.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, queueAlbumRefVersion)})
	require.NoError(t, err)

	defer db.Close()

	var schema int
	require.NoError(t, db.Read().QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema))
	assert.Equal(t, queueAlbumRefVersion, schema)

	backups, err := filepath.Glob(file + fmt.Sprintf(".v%d-*.bak", queueAlbumRefVersion-1))
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the database is backed up before migrating")

	assert.Equal(t, []string{
		"seq", "play_pos", "source", "ref", "title", "artist", "album", "year", "duration_ms", "codec",
		"bit_depth", "sample_rate", "bitrate", "album_ref",
	}, columns(t, db, "queue"))

	exec(t, db, `INSERT INTO queue (seq, play_pos, source, ref, title, album_ref)
		VALUES (2, 1, 'navidrome:3', CAST('song-9' AS BLOB), 'Angel', 'al-42')`)

	rows, err := db.Read().QueryContext(ctx, "SELECT album_ref FROM queue ORDER BY seq")
	require.NoError(t, err)

	defer rows.Close()

	var refs []string

	for rows.Next() {
		var ref string
		require.NoError(t, rows.Scan(&ref))

		refs = append(refs, ref)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"", "al-42"}, refs, "an entry queued before the migration has no album ref")
}
