// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOpenReadOnly covers reading a database another store owns, whose rows show at once, while
// every write through the read-only store fails and closing it leaves the owner working.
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
	assert.Equal(t, owner.Path(), reader.Path())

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

// TestOpenReadOnlyRefuses covers the databases a read-only open refuses: none there yet, which
// it leaves uncreated, an empty file without a schema, one a newer gofi wrote, a path under a
// file, which is a failure rather than no database, and a canceled context.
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

	newer := filepath.Join(dir, "newer.db")

	db, err := Open(ctx, newer, Options{Migrations: nil})
	require.NoError(t, err)

	_, err = db.writer.ExecContext(ctx, "PRAGMA user_version = 9999")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	_, err = OpenReadOnly(ctx, newer)
	require.ErrorIs(t, err, ErrNewerSchema)

	_, err = OpenReadOnly(ctx, filepath.Join(empty, "gofi.db"))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNoDatabase, "a path under a file is a failure")

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	_, err = OpenReadOnly(canceled, newer)
	require.ErrorIs(t, err, context.Canceled)
}
