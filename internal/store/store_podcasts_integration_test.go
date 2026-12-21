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

// TestPodcastsMigration covers migrating a database from the version before the podcasts:
//   - the old database is backed up.
//   - the podcasts and episodes tables arrive with their columns and defaults.
//   - a feed is added once, and an episode is known once per podcast by its GUID.
//   - removing a podcast removes its episodes.
func TestPodcastsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_podcasts.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO radio_stations (id, name, url, added) VALUES (1, 'FIP', 'https://fip.example/a', 1)`)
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

	assert.Equal(t, []string{
		"id", "feed_url", "title", "author", "image_url", "added", "refreshed", "etag", "last_modified",
	}, columns(t, db, "podcasts"))
	assert.Equal(t, []string{
		"id", "podcast_id", "guid", "title", "published", "duration_ms", "enclosure_url", "enclosure_type", "size",
		"description", "position_ms", "finished",
	}, columns(t, db, "episodes"))

	exec(t, db, `
		INSERT INTO podcasts (id, feed_url, title, added) VALUES (1, 'https://feeds.example/a', 'A', 10);
		INSERT INTO episodes (podcast_id, guid, title, enclosure_url) VALUES
			(1, 'g1', 'One', 'https://cdn.example/1.mp3'), (1, 'g2', 'Two', 'https://cdn.example/2.mp3')`)

	var author, etag string

	var refreshed, position, finished int

	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT p.author, p.etag, p.refreshed, e.position_ms, e.finished
		FROM podcasts p JOIN episodes e ON e.podcast_id = p.id WHERE e.guid = 'g1'`).
		Scan(&author, &etag, &refreshed, &position, &finished))
	assert.Equal(t, []any{"", "", 0, 0, 0}, []any{author, etag, refreshed, position, finished})

	failed := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO podcasts (feed_url, title, added) VALUES ('https://feeds.example/a', 'B', 1)`)

		return execErr
	})
	require.Error(t, failed, "a feed is added once")

	failed = db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO episodes (podcast_id, guid, title, enclosure_url)
			VALUES (1, 'g1', 'Again', 'https://cdn.example/1.mp3')`)

		return execErr
	})
	require.Error(t, failed, "an episode is known once per podcast")

	exec(t, db, `DELETE FROM podcasts WHERE id = 1`)

	var left int
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT count(*) FROM episodes`).Scan(&left))
	assert.Zero(t, left, "removing a podcast removes its episodes")
}

// TestPodcastPrivacyMigration covers migrating a database from the version before private feeds.
//
// The old database is backed up. The podcasts gain the private column, which is 0 for every podcast
// there is. Such a podcast keeps its feed address until gofi moves a private one to the secrets
// store.
func TestPodcastPrivacyMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_podcast_privacy.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO podcasts (id, feed_url, title, added) VALUES (1, 'https://feeds.example/a?auth=x', 'A', 1)`)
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

	assert.Equal(t, []string{
		"id", "feed_url", "title", "author", "image_url", "added", "refreshed", "etag", "last_modified", "private",
	}, columns(t, db, "podcasts"))

	var private int
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT private FROM podcasts WHERE id = 1`).Scan(&private))
	assert.Zero(t, private)
}
