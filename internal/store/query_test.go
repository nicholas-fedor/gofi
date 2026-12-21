// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errScan is the failure the failing scan returns.
var errScan = errors.New("scan refused")

// scanKey reads one settings key.
//
// Parameters:
//   - rows: the rows.
//
// Returns:
//   - string: the key.
//   - error: the scan failure.
func scanKey(rows *sql.Rows) (string, error) {
	var key string

	err := rows.Scan(&key)

	return key, err
}

// openTemp opens a store in a temporary directory and closes it after the test.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Store: the store.
func openTemp(t *testing.T) *Store {
	t.Helper()

	db, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// TestRows reads every row in order and nothing from an empty result, and fails with the query's or
// the scan's failure.
func TestRows(t *testing.T) {
	t.Parallel()

	db := openTemp(t)
	ctx := t.Context()

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		for _, key := range []string{"b", "a", "c"} {
			_, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES (?, '', 0)`, key)
			if err != nil {
				return err
			}
		}

		return nil
	}))

	keys, err := Rows(ctx, db.Read(), scanKey, `SELECT key FROM settings ORDER BY key`)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, keys)

	none, err := Rows(ctx, db.Read(), scanKey, `SELECT key FROM settings WHERE key = ?`, "z")
	require.NoError(t, err)
	assert.Nil(t, none)

	_, err = Rows(ctx, db.Read(), scanKey, `SELECT nope FROM settings`)
	require.Error(t, err)

	_, err = Rows(ctx, db.Read(), func(*sql.Rows) (string, error) { return "", errScan }, `SELECT key FROM settings`)
	require.ErrorIs(t, err, errScan)

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	_, err = Rows(canceled, db.Read(), scanKey, `SELECT key FROM settings`)
	require.ErrorIs(t, err, context.Canceled)
}

// TestAffected counts the rows a statement changed, and fails with the statement's failure.
func TestAffected(t *testing.T) {
	t.Parallel()

	db := openTemp(t)
	ctx := t.Context()

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		inserted, err := Affected(ctx, tx, `INSERT INTO settings (key, value, updated_at) VALUES ('a', '', 0), ('b', '', 0)`)
		require.NoError(t, err)
		assert.Equal(t, int64(2), inserted)

		missed, err := Affected(ctx, tx, `DELETE FROM settings WHERE key = 'z'`)
		require.NoError(t, err)
		assert.Zero(t, missed)

		_, err = Affected(ctx, tx, `DELETE FROM nowhere`)
		require.Error(t, err)

		return nil
	}))
}
