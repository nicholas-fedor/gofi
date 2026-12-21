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

// TestMirrorTrackAddedMigration covers migrating a database from the version before a copied track
// keeps when its server added it.
//
// The track copies made before have no such time, so they are deleted with what the mirror said of
// them, and each server's tracks are copied again. The album copies stay.
func TestMirrorTrackAddedMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_mirror_track_added.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `
		INSERT INTO mirror_state (source, kind, gen, marker, digest, synced)
		VALUES ('subsonic:1', 'albums', 7, 'scan 1', '1/a', 100), ('subsonic:1', 'tracks', 8, 'scan 1', '1/a', 100)`)
	exec(t, old, `
		INSERT INTO mirror_albums (source, gen, ref, who, artist_ref, album, year, tracks, duration_ms, genre, added)
		VALUES ('subsonic:1', 7, CAST('al-1' AS BLOB), 'Massive Attack', 'ar-1', 'Mezzanine', 1998, 11, 1, 'Trip Hop', 5)`)
	exec(t, old, `
		INSERT INTO mirror_tracks (gen, source, ref, title, artist, artist_ref, album, album_ref, year, duration_ms,
			codec, bit_depth, sample_rate, bitrate, disc, track_number, genre)
		VALUES (8, 'subsonic:1', CAST('t-1' AS BLOB), 'Angel', 'Massive Attack', 'ar-1', 'Mezzanine', 'al-1', 1998, 1,
			'FLAC', 16, 44100, 900, 1, 1, 'Trip Hop')`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	assert.Contains(t, columns(t, db, "mirror_tracks"), "added")

	// counts lists each table's rows left for the source.
	counts := map[string]int{}

	for _, query := range []string{
		"SELECT 'albums', COUNT(*) FROM mirror_albums",
		"SELECT 'tracks', COUNT(*) FROM mirror_tracks",
		"SELECT 'album copies', COUNT(*) FROM mirror_state WHERE kind = 'albums'",
		"SELECT 'track copies', COUNT(*) FROM mirror_state WHERE kind = 'tracks'",
	} {
		var (
			name  string
			count int
		)

		require.NoError(t, db.Read().QueryRowContext(ctx, query).Scan(&name, &count))

		counts[name] = count
	}

	assert.Equal(t, map[string]int{"albums": 1, "tracks": 0, "album copies": 1, "track copies": 0}, counts)
}
