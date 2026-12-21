// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// v9Rows fills a database at schema version 9 with:
//   - a source with a sync time and one without.
//   - local songs.
//   - synced songs from both sources, one of which shares a local song's title.
//   - a queue holding a local song, a synced song, and a song of a removed source, whose ID 7 is
//     above every source left.
const v9Rows = `
	INSERT INTO sources (id, kind, name, url, username, fields, added, server, synced_scan, extra) VALUES
		(1, 'subsonic', 'home', 'https://music.example', 'nick', 'apikey', 100, 'navidrome', 'scan-1', '{}'),
		(2, 'plex', 'den', 'https://den.example', '', 'account,token', 200, 'plex', '', '{"machineId":"m1"}');

	INSERT INTO tracks (id, root, path, size, mtime, codec, title, artist, album, source_id, ref) VALUES
		(1, '/music', CAST('/music/teardrop.flac' AS BLOB), 1, 1, 'flac', 'Teardrop', 'Massive Attack',
			'Mezzanine', 0, ''),
		(2, '/music', CAST('/music/angel.flac' AS BLOB), 1, 1, 'flac', 'Angel', 'Massive Attack', 'Mezzanine',
			0, ''),
		(3, 'source:1/', CAST('source:1/s1' AS BLOB), 1, 1, 'flac', 'Zephyrus', 'Remote Band', 'Far Album', 1,
			's1'),
		(4, 'source:2/', CAST('source:2/p1' AS BLOB), 1, 1, 'flac', 'Teardrop', 'Massive Attack', 'Mezzanine', 2,
			'p1');

	INSERT INTO queue (seq, play_pos, source, ref, title) VALUES
		(1, 0, 'local', CAST('/music/teardrop.flac' AS BLOB), 'Teardrop'),
		(2, 1, 'subsonic:1', CAST('s1' AS BLOB), 'Zephyrus'),
		(3, 2, 'plex:7', CAST('p9' AS BLOB), 'Gone');

	INSERT INTO player_state (id, current_seq, position_ms, volume, repeat_mode, shuffle)
		VALUES (1, 2, 1000, 0.5, 0, 0);`

// shippedUpTo returns gofi's own migrations up to and including version.
//
// Parameters:
//   - t: the test.
//   - version: the last version to include.
//
// Returns:
//   - fstest.MapFS: the migrations.
func shippedUpTo(t *testing.T, version int) fstest.MapFS {
	t.Helper()

	names, err := filepath.Glob(filepath.Join("migrations", "*.sql"))
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(names), version)

	files := fstest.MapFS{}

	for _, name := range names[:version] {
		body, readErr := os.ReadFile(name)
		require.NoError(t, readErr)

		files[path.Base(name)] = &fstest.MapFile{Data: body}
	}

	return files
}

// columns returns the column names of table, in order.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - table: the table.
//
// Returns:
//   - []string: the column names.
func columns(t *testing.T, db *store.Store, table string) []string {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(), "SELECT name FROM pragma_table_info(?)", table)
	require.NoError(t, err)

	defer rows.Close()

	var names []string

	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))

		names = append(names, name)
	}

	require.NoError(t, rows.Err())

	return names
}

// matches returns the IDs of the tracks the full-text index finds for query.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - query: the FTS5 query.
//
// Returns:
//   - []int64: the track IDs, in ID order.
func matches(t *testing.T, db *store.Store, query string) []int64 {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(),
		"SELECT rowid FROM tracks_fts WHERE tracks_fts MATCH ? ORDER BY rowid", query)
	require.NoError(t, err)

	defer rows.Close()

	ids := []int64{}

	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))

		ids = append(ids, id)
	}

	require.NoError(t, rows.Err())

	return ids
}

// exec runs statements in one write transaction.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - statements: the SQL.
func exec(t *testing.T, db *store.Store, statements string) {
	t.Helper()

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), statements)

		return err
	}))
}

// TestLiveSourcesMigration covers migrating a version 9 database:
//   - the synced songs leave the library and the full-text index while the local ones can still
//     be found.
//   - the delete trigger still removes a deleted track from the index.
//   - the source columns of the tracks are gone.
//   - the sources keep their IDs and details without the sync time, and no ID is given out again.
//   - the queue is untouched.
//   - the old database is backed up first.
func TestLiveSourcesMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 9)})
	require.NoError(t, err)
	exec(t, old, v9Rows)
	require.NoError(t, old.Close())

	// Migration 10 alone is under test, so later migrations stay out.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 10)})
	require.NoError(t, err)

	defer db.Close()

	var version int
	require.NoError(t, db.Read().QueryRowContext(ctx, "PRAGMA user_version").Scan(&version))
	assert.Equal(t, 10, version)

	backups, err := filepath.Glob(file + ".v9-*.bak")
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the version 9 database is backed up before migrating")

	assert.Equal(t, []int64{1}, matches(t, db, "teardrop"), "the local song stays findable, the synced copy goes")
	assert.Empty(t, matches(t, db, "zephyrus"), "the index no longer holds the synced songs")
	exec(t, db, "INSERT INTO tracks_fts (tracks_fts) VALUES ('integrity-check')")

	exec(t, db, "DELETE FROM tracks WHERE id = 2")
	assert.Empty(t, matches(t, db, "angel"), "deleting a track still removes it from the index")

	assert.Equal(t, []string{
		"id", "root", "path", "size", "mtime", "codec", "title", "artist", "album", "album_artist", "genre",
		"track_no", "disc_no", "year", "duration_ms",
	}, columns(t, db, "tracks"))
	assert.Equal(t, []string{
		"id", "kind", "name", "url", "username", "fields", "added", "server", "extra",
	}, columns(t, db, "sources"))

	var indexes int
	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_schema WHERE type = 'index' AND name = 'tracks_source'").Scan(&indexes))
	assert.Zero(t, indexes)

	var schema string
	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT sql FROM sqlite_schema WHERE type = 'table' AND name = 'sources'").Scan(&schema))
	assert.Contains(t, schema, "AUTOINCREMENT")

	sources := []string{}
	rows, err := db.Read().QueryContext(ctx, `
		SELECT id || '|' || kind || '|' || name || '|' || url || '|' || username || '|' || fields || '|' ||
			added || '|' || server || '|' || extra
		FROM sources ORDER BY id`)
	require.NoError(t, err)

	defer rows.Close()

	for rows.Next() {
		var row string
		require.NoError(t, rows.Scan(&row))

		sources = append(sources, row)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []string{
		"1|subsonic|home|https://music.example|nick|apikey|100|navidrome|{}",
		`2|plex|den|https://den.example||account,token|200|plex|{"machineId":"m1"}`,
	}, sources)

	var queued, current int
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT count(*) FROM queue").Scan(&queued))
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT current_seq FROM player_state").Scan(&current))
	assert.Equal(t, 3, queued, "the queue keeps every entry")
	assert.Equal(t, 2, current)

	var next int64
	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT seq FROM sqlite_sequence WHERE name = 'sources'").Scan(&next))
	assert.Equal(t, int64(7), next, "the sequence starts above the IDs the queue still names")

	assert.Equal(t, int64(8), addSource(t, db, "next"), "IDs still named by the queue are not given out")

	exec(t, db, "DELETE FROM sources WHERE name = 'next'")
	assert.Equal(t, int64(9), addSource(t, db, "after"), "a removed source's ID is not given out again")
}

// TestSourceInSearchMigration covers migrating a version 10 database. Every source already added
// comes out in search, and a source added later starts in search when the insert does not say.
func TestSourceInSearchMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 10)})
	require.NoError(t, err)
	assert.Equal(t, int64(1), addSource(t, old, "home"))
	assert.Equal(t, int64(2), addSource(t, old, "den"))
	require.NoError(t, old.Close())

	// Migration 11 alone is under test, so later migrations stay out.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 11)})
	require.NoError(t, err)

	defer db.Close()

	assert.Equal(t, []string{
		"id", "kind", "name", "url", "username", "fields", "added", "server", "extra", "in_search",
	}, columns(t, db, "sources"))

	addSource(t, db, "later")

	inSearch := map[string]int64{}
	rows, err := db.Read().QueryContext(ctx, "SELECT name, in_search FROM sources")
	require.NoError(t, err)

	defer rows.Close()

	for rows.Next() {
		var (
			name string
			on   int64
		)

		require.NoError(t, rows.Scan(&name, &on))

		inSearch[name] = on
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]int64{"home": 1, "den": 1, "later": 1}, inSearch)
}

// TestQueueFormatMigration covers migrating a version 11 database, whose queue gains the format
// columns after its own and reads an entry queued before with an unknown format.
func TestQueueFormatMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 11)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO queue (seq, play_pos, source, ref, title, artist, album, year, duration_ms)
		VALUES (1, 0, 'local', CAST('/music/teardrop.flac' AS BLOB), 'Teardrop', 'Massive Attack', 'Mezzanine',
			1998, 329000)`)
	require.NoError(t, old.Close())

	// Migration 12 alone is under test, so later migrations stay out.
	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 12)})
	require.NoError(t, err)

	defer db.Close()

	assert.Equal(t, []string{
		"seq", "play_pos", "source", "ref", "title", "artist", "album", "year", "duration_ms", "codec",
		"bit_depth", "sample_rate",
	}, columns(t, db, "queue"))

	var (
		codec                string
		bitDepth, sampleRate int
	)

	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT codec, bit_depth, sample_rate FROM queue").
		Scan(&codec, &bitDepth, &sampleRate))
	assert.Empty(t, codec)
	assert.Zero(t, bitDepth)
	assert.Zero(t, sampleRate)
}

// addSource adds a source named name.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - name: the source's name.
//
// Returns:
//   - int64: the new source's ID.
func addSource(t *testing.T, db *store.Store, name string) int64 {
	t.Helper()

	var id int64

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		return tx.QueryRowContext(t.Context(), `
			INSERT INTO sources (kind, name, url, added) VALUES ('subsonic', ?, 'https://x.example', 0)
			RETURNING id`, name).Scan(&id)
	}))

	return id
}

// TestSearchFollowsTagChanges covers the full-text index after updates. An update that leaves the
// searched tags as they were, such as a new change time, keeps the track findable. A changed tag
// replaces the old one in the index.
func TestSearchFollowsTagChanges(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)

	defer db.Close()

	exec(t, db, `INSERT INTO tracks (id, root, path, size, mtime, codec, title, artist, album, album_artist, genre)
		VALUES (1, '/m', CAST('/m/a.flac' AS BLOB), 1, 1, 'flac', 'Teardrop', 'Massive Attack', 'Mezzanine', '', 'Trip Hop')`)

	exec(t, db, "UPDATE tracks SET mtime = 2, title = title, artist = artist, album = album WHERE id = 1")
	assert.Equal(t, []int64{1}, matches(t, db, "teardrop"), "unchanged tags stay findable")

	exec(t, db, "UPDATE tracks SET title = 'Angel', genre = '' WHERE id = 1")
	assert.Empty(t, matches(t, db, "teardrop"), "the old title leaves the index")
	assert.Equal(t, []int64{1}, matches(t, db, "angel"), "the new title is found")
	assert.Empty(t, matches(t, db, "hop"), "a cleared genre leaves the index")

	exec(t, db, "INSERT INTO tracks_fts (tracks_fts) VALUES ('integrity-check')")
}
