// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestLibraryRevisionMigration covers migrating a database from the version before sources had the revision their
// library began at. Each source and each row kept from one has 0. The rows still belong to their sources.
func TestLibraryRevisionMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_library_revision.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)

	defer old.Close()

	exec(t, old, `INSERT INTO sources (id, kind, name, url, added) VALUES (3, 'subsonic', 'attic', 'http://attic', 5);
		INSERT INTO play_counts (source, ref, plays, last) VALUES ('subsonic:3', X'31', 2, 5);
		INSERT INTO favorites (kind, source, ref, title, added) VALUES ('track', 'subsonic:3', X'31', 'Angel', 5);
		INSERT INTO scrobble_queue (service, played_at, next_try) VALUES ('subsonic:3', 5, 5)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	assert.Equal(t, []string{"0", "0", "0", "0"}, texts(t, db, `SELECT CAST(library_revision AS TEXT) FROM sources
		UNION ALL SELECT CAST(library_revision AS TEXT) FROM play_counts
		UNION ALL SELECT CAST(library_revision AS TEXT) FROM favorites
		UNION ALL SELECT CAST(revision AS TEXT) FROM scrobble_queue`))
}
