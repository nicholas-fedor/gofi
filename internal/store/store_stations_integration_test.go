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

// shippedVersion returns the version of gofi's one migration whose file name ends in a suffix.
// A test of that migration then follows it when it is renumbered.
//
// Parameters:
//   - t: the test.
//   - suffix: the end of the file name, such as _station_details.sql.
//
// Returns:
//   - int: the migration's version.
func shippedVersion(t *testing.T, suffix string) int {
	t.Helper()

	names, err := filepath.Glob(filepath.Join("migrations", "*"+suffix))
	require.NoError(t, err)
	require.Len(t, names, 1)

	number, _, _ := strings.Cut(filepath.Base(names[0]), "_")

	version, err := strconv.Atoi(number)
	require.NoError(t, err)

	return version
}

// TestStationDetailsMigration covers migrating a database with stations and a queue entry from the
// version before the station details:
//   - the stations gain the detail columns after their own.
//   - every detail of a station added before reads as NULL, which a stream's report fills.
//   - the queue gains its bitrate column with 0 for the entry queued before.
//   - the old database is backed up first.
func TestStationDetailsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_station_details.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `
		INSERT INTO radio_stations (id, name, url, added) VALUES
			(1, 'Groove Salad', 'https://ice.somafm.com/groovesalad-128-mp3', 100),
			(2, 'FIP', 'https://fip.example/stream.mp3', 200);

		INSERT INTO queue (seq, play_pos, source, ref, title, codec, bit_depth, sample_rate)
			VALUES (1, 0, 'radio', CAST('https://fip.example/stream.mp3' AS BLOB), 'FIP', 'MP3', 0, 44100);`)
	require.NoError(t, old.Close())

	// This migration alone is under test, so later migrations stay out.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var schema int
	require.NoError(t, db.Read().QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema))
	assert.Equal(t, version, schema)

	backups, err := filepath.Glob(fmt.Sprintf("%s.v%d-*.bak", file, version-1))
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the database is backed up before migrating")

	// Another migration may come between the version before and this one, so the columns are
	// checked as the table's own first and this migration's last.
	stationColumns := columns(t, db, "radio_stations")
	require.GreaterOrEqual(t, len(stationColumns), 10)
	assert.Equal(t, []string{"id", "name", "url", "added"}, stationColumns[:4])
	assert.Equal(t, []string{"genre", "codec", "kbps", "variable", "country", "description"},
		stationColumns[len(stationColumns)-6:])

	var kept, blank int
	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT count(*) FROM radio_stations
		WHERE (id, name, url, added) IN (VALUES
			(1, 'Groove Salad', 'https://ice.somafm.com/groovesalad-128-mp3', 100),
			(2, 'FIP', 'https://fip.example/stream.mp3', 200))`).Scan(&kept))
	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT count(*) FROM radio_stations
		WHERE genre IS NULL AND codec IS NULL AND kbps IS NULL AND variable IS NULL AND country IS NULL
			AND description IS NULL`).Scan(&blank))
	assert.Equal(t, 2, kept, "every station keeps its name, URL and added time")
	assert.Equal(t, 2, blank, "every detail is unknown until given or reported")

	queueColumns := columns(t, db, "queue")
	require.GreaterOrEqual(t, len(queueColumns), 13)
	assert.Equal(t, []string{
		"seq", "play_pos", "source", "ref", "title", "artist", "album", "year", "duration_ms", "codec",
		"bit_depth", "sample_rate",
	}, queueColumns[:12])
	assert.Equal(t, "bitrate", queueColumns[len(queueColumns)-1])

	var (
		codec      string
		sampleRate int
		bitrate    int
	)

	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT codec, sample_rate, bitrate FROM queue").
		Scan(&codec, &sampleRate, &bitrate))
	assert.Equal(t, "MP3", codec, "the entry keeps its format")
	assert.Equal(t, 44100, sampleRate)
	assert.Zero(t, bitrate, "an entry queued before reads with an unknown bitrate")
}

// TestStationUUIDMigration covers migrating a database with stations from the version before the
// station UUIDs:
//   - the stations gain the uuid and homepage columns after their details.
//   - every station added before reads with both NULL and keeps its details.
//   - the old database is backed up first.
func TestStationUUIDMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_station_uuid.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `
		INSERT INTO radio_stations (id, name, url, added, genre, codec, kbps, variable, country) VALUES
			(1, 'Groove Salad', 'https://ice.somafm.com/groovesalad-128-mp3', 100, 'Ambient', 'MP3', 128, 0, 'US'),
			(2, 'FIP', 'https://fip.example/stream.mp3', 200, NULL, NULL, NULL, NULL, NULL);`)
	require.NoError(t, old.Close())

	// This migration alone is under test, so later migrations stay out.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var schema int
	require.NoError(t, db.Read().QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema))
	assert.Equal(t, version, schema)

	backups, err := filepath.Glob(fmt.Sprintf("%s.v%d-*.bak", file, version-1))
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the database is backed up before migrating")

	stationColumns := columns(t, db, "radio_stations")
	require.GreaterOrEqual(t, len(stationColumns), 12)
	assert.Equal(t, []string{"id", "name", "url", "added"}, stationColumns[:4])
	assert.Equal(t, []string{"uuid", "homepage"}, stationColumns[len(stationColumns)-2:])

	var kept, blank int
	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT count(*) FROM radio_stations
		WHERE (id, name, url, added, coalesce(genre, ''), coalesce(codec, ''), coalesce(kbps, 0)) IN (VALUES
			(1, 'Groove Salad', 'https://ice.somafm.com/groovesalad-128-mp3', 100, 'Ambient', 'MP3', 128),
			(2, 'FIP', 'https://fip.example/stream.mp3', 200, '', '', 0))`).Scan(&kept))
	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT count(*) FROM radio_stations WHERE uuid IS NULL AND homepage IS NULL`).Scan(&blank))
	assert.Equal(t, 2, kept, "every station keeps its name, URL, added time and details")
	assert.Equal(t, 2, blank, "no station added before came from radio-browser")
}
