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

// TestScrobbleQueueMigration covers migrating a database from the version before the scrobble
// queue:
//   - the links and queue tables come with their columns.
//   - a play waits with its service and timestamp.
//   - a service links once.
//   - the sources stay as they were.
//   - the old database is backed up first.
//
// The version comes from the migration's file name, which lets the test follow the migration when
// it is renumbered.
func TestScrobbleQueueMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_scrobble_queue.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO sources (id, kind, name, url, added) VALUES (3, 'subsonic', 'Den', 'https://den', 1)`)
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

	assert.Equal(t, []string{"service", "username", "linked"}, columns(t, db, "scrobble_links"))
	assert.Equal(t, []string{
		"id", "service", "played_at", "artist", "title", "album", "length", "ref", "attempts", "next_try",
	}, columns(t, db, "scrobble_queue"))

	exec(t, db, `
		INSERT INTO scrobble_links (service, username, linked) VALUES ('listenbrainz', 'nick', 100);
		INSERT INTO scrobble_queue (service, played_at, artist, title, next_try)
			VALUES ('listenbrainz', 200, 'Massive Attack', 'Angel', 200);`)

	err = db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx,
			`INSERT INTO scrobble_links (service, username, linked) VALUES ('listenbrainz', 'other', 300)`)

		return execErr
	})
	require.Error(t, err, "a service links to one account at a time")

	var (
		service  string
		attempts int
		album    string
	)

	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT service, attempts, album FROM scrobble_queue").
		Scan(&service, &attempts, &album))
	assert.Equal(t, "listenbrainz", service)
	assert.Zero(t, attempts, "a queued play starts with no failed attempts")
	assert.Empty(t, album, "an unknown album reads as empty")

	var sources int
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT count(*) FROM sources WHERE id = 3").Scan(&sources))
	assert.Equal(t, 1, sources, "the sources stay")
}
