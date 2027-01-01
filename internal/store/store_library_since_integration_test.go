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

// TestLibrarySinceMigration covers migrating a database from the version before sources had the time their
// library began. Each source has 0, which means that its library never changed.
func TestLibrarySinceMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_library_since.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)

	defer old.Close()

	exec(t, old, `INSERT INTO sources (id, kind, name, url, added) VALUES (3, 'subsonic', 'attic', 'http://attic', 5)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var since int64
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT library_since FROM sources WHERE id = 3`).Scan(&since))
	assert.Zero(t, since)
}
