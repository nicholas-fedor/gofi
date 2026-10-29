// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

	assert.Empty(t, empty.Path())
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
