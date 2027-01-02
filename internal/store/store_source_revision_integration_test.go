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

// TestSourceRevisionMigration covers migrating a database from the version before sources had revisions. Each
// source and the copy of its listings are at the same revision. The source still lists from the copy.
func TestSourceRevisionMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_source_revision.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO sources (id, kind, name, url, added) VALUES (3, 'subsonic', 'attic', 'http://attic', 5)`)
	exec(t, old, `INSERT INTO mirror_state (source, kind, gen, marker, digest, synced)
		VALUES ('subsonic:3', 'albums', 7, 'scan 1', 'digest 1', 5)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var gen int64
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT gen FROM mirror_state
		JOIN sources ON source = sources.kind || ':' || id AND mirror_state.revision = sources.revision`).Scan(&gen))
	assert.Equal(t, int64(7), gen)
}
