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

// TestTrackGainMigration covers migrating a database with tracks and a queue entry from the version
// before the gain migration:
//   - the old database is backed up.
//   - the tracks gain the gain columns after their own.
//   - the tracks indexed before read with no gain data and with their loudness tags not read,
//     which makes the next scan read them.
//   - the queue gains its gain columns with NULL for the entry queued before.
//   - recording gain data leaves the full-text index alone.
func TestTrackGainMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_track_gain.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO tracks (id, root, path, size, mtime, codec, title, probed) VALUES
		(1, '/music', CAST('/music/angel.flac' AS BLOB), 1, 1, 'flac', 'Angel', 1);
		INSERT INTO queue (seq, play_pos, source, ref, title)
		VALUES (1, 0, 'local', CAST('/music/angel.flac' AS BLOB), 'Angel')`)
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

	tracks := columns(t, db, "tracks")
	require.GreaterOrEqual(t, len(tracks), 5)
	assert.Equal(t, []string{"track_gain", "track_peak", "album_gain", "album_peak", "gain_read"},
		tracks[len(tracks)-5:])

	queue := columns(t, db, "queue")
	require.GreaterOrEqual(t, len(queue), 4)
	assert.Equal(t, []string{"track_gain", "track_peak", "album_gain", "album_peak"}, queue[len(queue)-4:])

	var unread, noGain, queueNoGain int
	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE gain_read = 0),
			count(*) FILTER (WHERE track_gain IS NULL AND track_peak IS NULL AND album_gain IS NULL
				AND album_peak IS NULL),
			(SELECT count(*) FROM queue WHERE track_gain IS NULL AND track_peak IS NULL
				AND album_gain IS NULL AND album_peak IS NULL)
		FROM tracks`).Scan(&unread, &noGain, &queueNoGain))
	assert.Equal(t, 1, unread, "tracks indexed before the migration have their tags read by the next scan")
	assert.Equal(t, 1, noGain)
	assert.Equal(t, 1, queueNoGain, "an entry queued before the migration has no gain data")

	exec(t, db, "UPDATE tracks SET track_gain = -7.1, track_peak = 0.98, gain_read = 1 WHERE id = 1")

	var gain, peak sql.NullFloat64
	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT track_gain, track_peak FROM tracks WHERE id = 1").Scan(&gain, &peak))
	assert.Equal(t, sql.NullFloat64{Float64: -7.1, Valid: true}, gain)
	assert.Equal(t, sql.NullFloat64{Float64: 0.98, Valid: true}, peak)
	assert.Equal(t, []int64{1}, matches(t, db, "angel"), "recording gain data keeps the track findable")
	exec(t, db, "INSERT INTO tracks_fts (tracks_fts) VALUES ('integrity-check')")
}
