// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"database/sql"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// awkwardPath returns a database path whose directory needs URI escaping.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the path.
func awkwardPath(t *testing.T) string {
	t.Helper()

	folder := "Application Support #1 %20 ?x"
	if runtime.GOOS == "windows" {
		// Windows allows no ? in a name.
		folder = "Application Support #1 %20 x"
	}

	return filepath.Join(t.TempDir(), folder, "gofi.db")
}

// pragma returns the value of the named SQLite pragma on db.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - name: the pragma's name.
//
// Returns:
//   - string: its value.
func pragma(t *testing.T, db *sql.DB, name string) string {
	t.Helper()

	var value string
	require.NoError(t, db.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&value))

	return value
}
