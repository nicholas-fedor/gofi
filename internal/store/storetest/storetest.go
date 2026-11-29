// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package storetest

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Backups returns the backups of a database that a migration from version took, as
// [store.Open] names them beside the database.
//
// Parameters:
//   - t: the test.
//   - path: the database file.
//   - version: the schema version the backup holds.
//
// Returns:
//   - []string: the backup files.
func Backups(t *testing.T, path string, version int) []string {
	t.Helper()

	backups, err := filepath.Glob(fmt.Sprintf("%s.v%d-*.bak", path, version))
	require.NoError(t, err)

	return backups
}

// File returns the file a database is in, as SQLite names it, for a test that reads the file
// itself.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - string: the file's path.
func File(t *testing.T, db *store.Store) string {
	t.Helper()

	var file string

	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&file))

	return file
}

// Outdated creates the database at path one schema migration behind the latest, with no rows. That
// is how the gofi before the last migration left it.
//
// Parameters:
//   - t: the test.
//   - path: the database file, which must not exist yet.
//
// Returns:
//   - int: the schema version the database holds.
func Outdated(t *testing.T, path string) int {
	t.Helper()

	all := migrations(t)

	names, err := fs.Glob(all, "*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, names)

	older := fstest.MapFS{}

	for _, name := range names[:len(names)-1] {
		data, readErr := fs.ReadFile(all, name)
		require.NoError(t, readErr)

		older[name] = &fstest.MapFile{Data: data, Mode: 0, ModTime: time.Time{}, Sys: nil}
	}

	db, err := store.Open(t.Context(), path, store.Options{Migrations: older})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	return len(names) - 1
}

// migrations returns gofi's schema migrations from the source tree. go test runs a test in its
// package's directory, so the migrations are found from there upwards.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - [fs.FS]: the migrations folder.
func migrations(t *testing.T) fs.FS {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		candidate := filepath.Join(dir, "internal", "store", "migrations")

		info, statErr := os.Stat(candidate)
		if statErr == nil && info.IsDir() {
			return os.DirFS(candidate)
		}

		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "no internal/store/migrations above the test's directory")

		dir = parent
	}
}
