// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package storetest

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestOpen covers a database at the latest schema, which a read-only open takes, and a second one
// that shares no rows with the first.
func TestOpen(t *testing.T) {
	t.Parallel()

	first, second := Open(t), Open(t)

	require.NoError(t, first.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO settings (key, value, updated_at) VALUES ('ui.theme', 'nord', 0)`)

		return err
	}))

	for db, want := range map[*store.Store]int{first: 1, second: 0} {
		var rows int

		require.NoError(t, db.Read().QueryRowContext(t.Context(), `SELECT count(*) FROM settings`).Scan(&rows))
		assert.Equal(t, want, rows)
	}

	reader, err := store.OpenReadOnly(t.Context(), File(t, first))
	require.NoError(t, err)
	require.NoError(t, reader.Close())

	require.NoError(t, second.Close(), "a test may close it before it ends")
}

// TestDataDir covers a data directory whose database needs no migration and is private to the user.
func TestDataDir(t *testing.T) {
	t.Parallel()

	path := filepath.Join(DataDir(t), "gofi.db")

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, databaseMode, info)

	db, err := store.OpenReadOnly(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
}

// TestOutdated covers the database one migration behind:
//   - a read-only open refuses it as outdated.
//   - opening it migrates it and keeps a backup at its old version, which Backups finds.
//   - it reads afterwards.
func TestOutdated(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "gofi.db")

	version := Outdated(t, path)
	require.Positive(t, version)

	_, err := store.OpenReadOnly(ctx, path)
	require.ErrorIs(t, err, store.ErrSchemaOutdated)
	assert.Contains(t, err.Error(), fmt.Sprintf("schema %d, this gofi knows %d", version, version+1))
	assert.Empty(t, Backups(t, path, version), "a refused read takes no backup")

	db, err := store.Open(ctx, path, store.Options{Migrations: nil})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	assert.Len(t, Backups(t, path, version), 1, "the migration backs the old schema up")

	reader, err := store.OpenReadOnly(ctx, path)
	require.NoError(t, err, "the migrated database reads")
	require.NoError(t, reader.Close())
}

// TestFile covers the file a database is in, which is the path it was opened at.
func TestFile(t *testing.T) {
	t.Parallel()

	// SQLite resolves links, such as the one macOS keeps its temporary folder behind.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	path := filepath.Join(dir, "gofi.db")

	db, err := store.Open(t.Context(), path, store.Options{Migrations: nil})
	require.NoError(t, err)

	defer func() { assert.NoError(t, db.Close()) }()

	assert.Equal(t, path, File(t, db))
}
