// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOpenReadOnly covers reading a database another store owns, whose rows show at once. Every
// write through the read-only store fails, and closing it leaves the owner working.
func TestOpenReadOnly(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := awkwardPath(t)

	owner, err := Open(ctx, path, Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, owner.Close()) })

	put := func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, "INSERT INTO settings (key, value, updated_at) VALUES ('ui.theme', 'nord', 1)")

		return execErr
	}

	require.NoError(t, owner.Write(ctx, put))

	reader, err := OpenReadOnly(ctx, path)
	require.NoError(t, err)

	var theme string

	require.NoError(t, reader.Read().QueryRowContext(ctx, "SELECT value FROM settings WHERE key = 'ui.theme'").
		Scan(&theme))
	assert.Equal(t, "nord", theme)
	assert.Equal(t, owner.path, reader.path)

	require.ErrorIs(t, reader.Write(ctx, put), ErrReadOnly)
	require.ErrorIs(t, reader.Backup(ctx, filepath.Join(t.TempDir(), "copy.db")), ErrReadOnly)

	_, err = reader.Read().ExecContext(ctx, "DELETE FROM settings")
	require.Error(t, err, "the read pool takes no writes")

	require.NoError(t, reader.Close())
	require.NoError(t, owner.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, "DELETE FROM settings")

		return execErr
	}))
}

// TestOpenReadOnlyRefuses covers the databases a read-only open refuses:
//   - none there yet, which the read leaves uncreated.
//   - an empty file without a schema.
//   - one an older gofi wrote, which needs the migration only Open runs.
//   - one a newer gofi wrote.
//   - a path under a file, which is a failure rather than no database.
//   - a canceled context.
func TestOpenReadOnlyRefuses(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	dir := t.TempDir()

	missing := filepath.Join(dir, "missing", "gofi.db")

	_, err := OpenReadOnly(ctx, missing)
	require.ErrorIs(t, err, ErrNoDatabase)

	_, err = os.Stat(filepath.Dir(missing))
	require.ErrorIs(t, err, os.ErrNotExist, "nothing is created")

	empty := filepath.Join(dir, "empty.db")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))

	_, err = OpenReadOnly(ctx, empty)
	require.ErrorIs(t, err, ErrNoDatabase, "an empty file holds no schema")

	older := filepath.Join(dir, "older.db")

	db, err := Open(ctx, older, Options{Migrations: allButLast(t)})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	_, err = OpenReadOnly(ctx, older)
	require.ErrorIs(t, err, ErrSchemaOutdated)
	require.NotErrorIs(t, err, ErrNewerSchema, "an older schema is no newer one")
	assert.Contains(t, err.Error(), fmt.Sprintf("schema %d, this gofi knows %d", latest(t)-1, latest(t)))

	newer := filepath.Join(dir, "newer.db")

	db, err = Open(ctx, newer, Options{Migrations: nil})
	require.NoError(t, err)

	_, err = db.writer.ExecContext(ctx, "PRAGMA user_version = 9999")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	_, err = OpenReadOnly(ctx, newer)
	require.ErrorIs(t, err, ErrNewerSchema)

	_, err = OpenReadOnly(ctx, filepath.Join(empty, "gofi.db"))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNoDatabase, "a path under a file is a failure")

	_, err = OpenReadOnly(ctx, filepath.Join(empty, "data", "gofi.db"))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNoDatabase, "a path further under a file is a failure")

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	_, err = OpenReadOnly(canceled, newer)
	require.ErrorIs(t, err, context.Canceled)
}

// allButLast returns gofi's own migrations without the last one.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - fstest.MapFS: the migrations.
func allButLast(t *testing.T) fstest.MapFS {
	t.Helper()

	own, err := fs.Sub(embedded, "migrations")
	require.NoError(t, err)

	names, err := fs.Glob(own, "*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, names)

	older := fstest.MapFS{}

	for _, name := range names[:len(names)-1] {
		data, readErr := fs.ReadFile(own, name)
		require.NoError(t, readErr)

		older[name] = &fstest.MapFile{Data: data}
	}

	return older
}

// latest returns the schema version of gofi's own migrations.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - int: the version.
func latest(t *testing.T) int {
	t.Helper()

	steps, err := embeddedMigrations()
	require.NoError(t, err)

	return len(steps)
}

// TestOpenEmpty covers the empty database in memory:
//   - it holds gofi's whole schema and no rows.
//   - its one connection serves one read after another.
//   - every write fails.
//   - it has no file.
func TestOpenEmpty(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	empty, err := OpenEmpty(ctx)
	require.NoError(t, err)

	steps, err := embeddedMigrations()
	require.NoError(t, err)

	version, err := schemaVersion(ctx, empty.Read())
	require.NoError(t, err)
	assert.Equal(t, len(steps), version, "the latest schema")

	for _, table := range []string{"settings", "sources", "radio_stations", "scrobble_queue"} {
		var count int

		require.NoError(t, empty.Read().QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count), table)
		assert.Zero(t, count, table)
	}

	put := func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, "INSERT INTO settings (key, value, updated_at) VALUES ('ui.theme', 'nord', 1)")

		return execErr
	}

	require.ErrorIs(t, empty.Write(ctx, put), ErrReadOnly)
	require.ErrorIs(t, empty.Backup(ctx, filepath.Join(t.TempDir(), "copy.db")), ErrReadOnly)

	_, err = empty.Read().ExecContext(ctx, "DELETE FROM settings")
	require.Error(t, err, "the read pool takes no writes")

	assert.Empty(t, empty.path)
	require.NoError(t, empty.Close())
}

// TestOpenEmptyCanceled covers a context that ends before the schema is built, which the open
// reports.
func TestOpenEmptyCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := OpenEmpty(ctx)
	require.ErrorIs(t, err, context.Canceled)
}
