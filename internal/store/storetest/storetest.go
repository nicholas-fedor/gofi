// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// databaseMode is the mode of the databases, which only the test's user reads.
const databaseMode = 0o600

// migrated returns the migrated database every test starts from, which its first call creates.
var migrated = sync.OnceValues(migrate)

// Backups returns the backups of a database that a migration from version took.
//
// Parameters:
//   - t: the test.
//   - path: the database file.
//   - version: the schema version of the database in the backup.
//
// Returns:
//   - []string: the backup files.
func Backups(t *testing.T, path string, version int) []string {
	t.Helper()

	backups, err := filepath.Glob(fmt.Sprintf("%s.v%d-*.bak", path, version))
	require.NoError(t, err)

	return backups
}

// Exec runs statements on a database, such as for the rows a test starts from.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - query: the statements.
func Exec(t *testing.T, db *store.Store, query string) {
	t.Helper()

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), query)

		return err //nolint:wrapcheck // The test fails with the database's own error.
	}))
}

// File returns the file a database is in for a test that reads the file itself.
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

// Outdated creates a database that is one schema migration behind the latest, with no rows.
//
// Parameters:
//   - t: the test.
//   - path: the database file, which must not exist yet.
//
// Returns:
//   - int: the schema version of the database.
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

// Open creates a database with the latest schema and no rows, and opens it. The database is closed
// when the test ends, and a test may close it sooner.
//
// It starts as a copy of one that is migrated once for each test program, since migrating a
// database takes far longer than most tests.
//
// Parameters:
//   - tb: the test.
//
// Returns:
//   - *store.Store: the open database.
func Open(tb testing.TB) *store.Store {
	tb.Helper()

	db, err := store.Open(tb.Context(), database(DataDir(tb)), store.Options{Migrations: nil})
	require.NoError(tb, err)
	tb.Cleanup(func() { assert.NoError(tb, db.Close()) })

	return db
}

// DataDir returns a data directory of the test's own with a database as [Open] creates it, for a
// test that opens a session on the directory or runs a command there.
//
// Parameters:
//   - tb: the test.
//
// Returns:
//   - string: the directory.
func DataDir(tb testing.TB) string {
	tb.Helper()

	data, err := migrated()
	require.NoError(tb, err)

	dir := tb.TempDir()
	require.NoError(tb, os.WriteFile(database(dir), data, databaseMode))

	return dir
}

// database returns the path of the database in a data directory.
//
// Parameters:
//   - dir: the data directory.
//
// Returns:
//   - string: the path.
func database(dir string) string {
	at := dirs.Dirs{Data: dir, Config: "", Cache: "", State: "", Runtime: "", Temp: ""}

	return at.Database()
}

// migrate creates a database with the latest schema and no rows in a temporary directory.
//
// Returns:
//   - []byte: the database file.
//   - error: the failure to create or read it.
func migrate() ([]byte, error) {
	dir, err := os.MkdirTemp("", "gofi-storetest-")
	if err != nil {
		return nil, fmt.Errorf("create template directory: %w", err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	path := database(dir)

	// Every test shares the copy, so it is made outside the context of the test that asks first.
	db, err := store.Open(context.Background(), path, store.Options{Migrations: nil})
	if err != nil {
		return nil, fmt.Errorf("migrate template: %w", err)
	}

	err = db.Close()
	if err != nil {
		return nil, fmt.Errorf("close template: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read template: %w", err)
	}

	return data, nil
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
