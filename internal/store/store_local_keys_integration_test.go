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

// TestLocalKeysMigration covers migrating a version 29 database, whose settings of the local files
// keep their values under the local prefix while the other settings stay as they are.
func TestLocalKeysMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 29)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO settings (key, value, updated_at)
		VALUES ('library.paths', '["/m"]', 1), ('library.watch', 'false', 1),
			('library.poll_minutes', '30', 1), ('ui.theme', 'nord', 1)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, 30)})
	require.NoError(t, err)

	defer db.Close()

	values := map[string]string{}
	rows, err := db.Read().QueryContext(ctx, "SELECT key, value FROM settings")
	require.NoError(t, err)

	defer rows.Close()

	for rows.Next() {
		var key, value string
		require.NoError(t, rows.Scan(&key, &value))

		values[key] = value
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]string{
		"local.paths": `["/m"]`, "local.watch": "false", "local.poll_minutes": "30", "ui.theme": "nord",
	}, values)
}
