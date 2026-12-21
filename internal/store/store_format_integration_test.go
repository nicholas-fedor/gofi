// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// trackFormatVersion returns the schema version of the migration that adds the track format
// columns, read from its file name. Reading the name lets the test follow the migration wherever it
// is numbered.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - int: the version.
func trackFormatVersion(t *testing.T) int {
	t.Helper()

	names, err := filepath.Glob(filepath.Join("migrations", "*_track_format.sql"))
	require.NoError(t, err)
	require.Len(t, names, 1)

	prefix, _, _ := strings.Cut(filepath.Base(names[0]), "_")

	version, err := strconv.Atoi(prefix)
	require.NoError(t, err)

	return version
}

// TestTrackFormatMigration covers migrating a database with tracks from the version before the
// track format migration:
//   - the old database is backed up.
//   - the tracks gain the format columns after their own.
//   - the tracks indexed before read with no format and as not probed, which makes the next scan
//     probe them.
//   - the full-text index still follows tag changes, from updates and upserts alike, while its
//     update trigger leaves format changes alone.
func TestTrackFormatMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := trackFormatVersion(t)

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO tracks (id, root, path, size, mtime, codec, title, artist, album) VALUES
		(1, '/music', CAST('/music/angel.flac' AS BLOB), 1, 1, 'flac', 'Angel', 'Massive Attack', 'Mezzanine'),
		(2, '/music', CAST('/music/teardrop.mp3' AS BLOB), 1, 1, 'mp3', 'Teardrop', 'Massive Attack', 'Mezzanine')`)
	require.NoError(t, old.Close())

	// Later migrations stay out, so the migration under test is the last one applied.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var schema int
	require.NoError(t, db.Read().QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema))
	assert.Equal(t, version, schema)

	backups, err := filepath.Glob(file + fmt.Sprintf(".v%d-*.bak", version-1))
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the database is backed up before migrating")

	names := columns(t, db, "tracks")
	require.GreaterOrEqual(t, len(names), 4)
	assert.Equal(t, []string{"stream_codec", "bit_depth", "sample_rate", "probed"}, names[len(names)-4:])

	var unprobed, noFormat int
	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE probed = 0),
			count(*) FILTER (WHERE stream_codec IS NULL AND bit_depth IS NULL AND sample_rate IS NULL)
		FROM tracks`).Scan(&unprobed, &noFormat))
	assert.Equal(t, 2, unprobed, "tracks indexed before the migration are probed by the next scan")
	assert.Equal(t, 2, noFormat)

	var trigger string
	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = 'tracks_au'").Scan(&trigger))
	assert.Contains(t, trigger, "UPDATE OF title, artist, album, album_artist, genre ON tracks",
		"recording a format does not rewrite the full-text index")

	exec(t, db, "UPDATE tracks SET stream_codec = 'FLAC', bit_depth = 16, sample_rate = 44100, probed = 1 WHERE id = 1")
	exec(t, db, "UPDATE tracks SET title = 'Risingson' WHERE id = 2")
	exec(t, db, `INSERT INTO tracks (root, path, size, mtime, codec, title) VALUES
		('/music', CAST('/music/angel.flac' AS BLOB), 2, 2, 'flac', 'Angel Dub')
		ON CONFLICT (path) DO UPDATE SET title = excluded.title`)

	assert.Equal(t, []int64{1}, matches(t, db, "dub"), "an upsert's tag change reaches the index")
	assert.Equal(t, []int64{2}, matches(t, db, "risingson"), "an update's tag change reaches the index")
	assert.Empty(t, matches(t, db, "teardrop"))
	exec(t, db, "INSERT INTO tracks_fts (tracks_fts) VALUES ('integrity-check')")
}
