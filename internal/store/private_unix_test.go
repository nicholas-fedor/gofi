// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// assertMode checks a file's permission bits.
//
// Parameters:
//   - t: the test.
//   - path: the file.
//   - want: the permission bits.
func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, want, info.Mode().Perm(), path)
}

// TestOpenCreatesPrivateFiles covers a new database, its WAL and shared-memory files while it is
// open, and a backup being readable by the owner only, with nothing to tighten.
func TestOpenCreatesPrivateFiles(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "data", "gofi.db")

	s, err := Open(t.Context(), path, Options{})
	require.NoError(t, err)

	defer s.Close()

	require.NoError(t, s.Write(t.Context(), func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(t.Context(), "INSERT INTO settings (key, value, updated_at) VALUES ('a', 'b', 0)")

		return execErr
	}))

	assertMode(t, filepath.Dir(path), dirMode)
	assertMode(t, path, fileMode)
	assertMode(t, path+"-wal", fileMode)
	assertMode(t, path+"-shm", fileMode)
	assert.Nil(t, s.Tightened())

	backup := filepath.Join(filepath.Dir(path), "copy.db")
	require.NoError(t, s.Backup(t.Context(), backup))
	assertMode(t, backup, fileMode)

	copied, err := Open(t.Context(), backup, Options{})
	require.NoError(t, err, "the backup is a database")
	require.NoError(t, copied.Close())
}

// TestOpenTightensExistingFiles covers a database, a WAL file left behind, and an old backup that
// others may read. Open:
//   - takes their permissions away.
//   - lists them for the caller to log.
//   - leaves other files and private ones alone.
//
// The backup a migration then takes is private too, and opening again finds nothing to tighten.
func TestOpenTightensExistingFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "gofi.db")
	v1 := "CREATE TABLE things (id INTEGER PRIMARY KEY) STRICT;"
	v2 := "ALTER TABLE things ADD COLUMN note TEXT;"

	s, err := Open(t.Context(), path, Options{Migrations: migrationsFS(v1)})
	require.NoError(t, err)
	require.NoError(t, s.Close())

	oldBackup := path + ".v1-20260101T000000.bak"
	other := filepath.Join(dir, "notes.txt")

	for _, file := range []string{path + "-wal", oldBackup, other} {
		require.NoError(t, os.WriteFile(file, nil, fileMode))
	}

	for file, mode := range map[string]os.FileMode{path: 0o644, path + "-wal": 0o640, oldBackup: 0o604, other: 0o644} {
		require.NoError(t, os.Chmod(file, mode))
	}

	s, err = Open(t.Context(), path, Options{Migrations: migrationsFS(v1, v2)})
	require.NoError(t, err)

	assert.ElementsMatch(t, []string{path, path + "-wal", oldBackup}, s.Tightened())
	assertMode(t, path, fileMode)
	assertMode(t, path+"-wal", fileMode)
	assertMode(t, path+"-shm", fileMode)
	assertMode(t, oldBackup, fileMode)
	assertMode(t, other, 0o644)

	backups, err := filepath.Glob(path + ".v1-2*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 2, "the migration took a backup beside the old one")

	for _, backup := range backups {
		assertMode(t, backup, fileMode)
	}

	require.NoError(t, s.Close())

	s, err = Open(t.Context(), path, Options{Migrations: migrationsFS(v1, v2)})
	require.NoError(t, err)
	assert.Nil(t, s.Tightened(), "every file is private already")
	require.NoError(t, s.Close())
}

// TestTighten covers taking the group's and everyone else's bits off a file. It also covers leaving
// alone a private file, one that is read-only for its owner, a directory, and a file that is
// missing.
func TestTighten(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// tests lists each file's mode and what tighten leaves it.
	tests := []struct {
		// name names the file.
		name string
		// mode is the file's mode before.
		mode os.FileMode
		// want is the mode after.
		want os.FileMode
		// changed reports whether tighten changes it.
		changed bool
	}{
		{name: "shared", mode: 0o644, want: 0o600, changed: true},
		{name: "group", mode: 0o660, want: 0o600, changed: true},
		{name: "world-readable read-only", mode: 0o444, want: 0o400, changed: true},
		{name: "private", mode: 0o600, want: 0o600, changed: false},
		{name: "owner read-only", mode: 0o400, want: 0o400, changed: false},
	}

	for _, test := range tests {
		path := filepath.Join(dir, test.name)
		require.NoError(t, os.WriteFile(path, nil, fileMode))
		require.NoError(t, os.Chmod(path, test.mode))

		changed, err := tighten(path)
		require.NoError(t, err)
		assert.Equal(t, test.changed, changed, test.name)
		assertMode(t, path, test.want)
	}

	sub := filepath.Join(dir, "sub")
	require.NoError(t, os.Mkdir(sub, 0o755))

	changed, err := tighten(sub)
	require.NoError(t, err)
	assert.False(t, changed, "a directory is not a database file")
	assertMode(t, sub, 0o755)

	changed, err = tighten(filepath.Join(dir, "missing"))
	require.NoError(t, err)
	assert.False(t, changed)
}
