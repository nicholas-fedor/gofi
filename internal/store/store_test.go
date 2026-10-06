// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errAbort = errors.New("abort")

// awkwardPath returns a database path whose directory needs URI escaping.
func awkwardPath(t *testing.T) string {
	t.Helper()

	return filepath.Join(t.TempDir(), "Application Support #1 %20 ?x", "gofi.db")
}

func migrationsFS(steps ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for i, body := range steps {
		files[fmt.Sprintf("%04d_step.sql", i+1)] = &fstest.MapFile{Data: []byte(body)}
	}

	return files
}

func pragma(t *testing.T, db *sql.DB, name string) string {
	t.Helper()

	var value string
	require.NoError(t, db.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&value))

	return value
}

func TestOpenCreatesDatabaseAtExactPath(t *testing.T) {
	t.Parallel()

	path := awkwardPath(t)

	s, err := Open(t.Context(), path, Options{})
	require.NoError(t, err)

	defer s.Close()

	_, err = os.Stat(path)
	require.NoError(t, err, "the file is created at the literal path, not a URI-mangled one")
	assert.Equal(t, path, s.Path())

	info, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(dirMode), info.Mode().Perm())

	assert.Equal(t, "wal", pragma(t, s.writer, "journal_mode"))
	assert.Equal(t, "1", pragma(t, s.writer, "foreign_keys"))
	assert.Equal(t, "1", pragma(t, s.writer, "synchronous"), "NORMAL")

	migrations, err := loadMigrations(os.DirFS("migrations"))
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(len(migrations)), pragma(t, s.writer, "user_version"))

	var count int

	err = s.Read().QueryRowContext(t.Context(), "SELECT count(*) FROM settings").Scan(&count)
	require.NoError(t, err)
	assert.Zero(t, count)
}

func TestReadPoolRejectsWrites(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	defer s.Close()

	_, err = s.Read().ExecContext(t.Context(),
		"INSERT INTO settings (key, value, updated_at) VALUES ('a', 'b', 0)")
	require.Error(t, err)
}

func TestWrite(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	defer s.Close()

	insert := func(key string) func(tx *sql.Tx) error {
		return func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(t.Context(),
				"INSERT INTO settings (key, value, updated_at) VALUES (?, 'v', 0)", key)

			return execErr
		}
	}

	require.NoError(t, s.Write(t.Context(), insert("kept")))

	err = s.Write(t.Context(), func(tx *sql.Tx) error {
		require.NoError(t, insert("dropped")(tx))

		return errAbort
	})
	require.ErrorIs(t, err, errAbort)

	var keys []string

	rows, err := s.Read().QueryContext(t.Context(), "SELECT key FROM settings ORDER BY key")
	require.NoError(t, err)

	defer rows.Close()

	for rows.Next() {
		var key string
		require.NoError(t, rows.Scan(&key))

		keys = append(keys, key)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"kept"}, keys, "a failed write is rolled back")
}

func TestConcurrentWritesSerialize(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	defer s.Close()

	require.NoError(t, s.Write(t.Context(), func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(t.Context(),
			"INSERT INTO settings (key, value, updated_at) VALUES ('n', '0', 0)")

		return execErr
	}))

	var wg sync.WaitGroup

	for range 20 {
		wg.Go(func() {
			assert.NoError(t, s.Write(t.Context(), func(tx *sql.Tx) error {
				_, execErr := tx.ExecContext(t.Context(),
					"UPDATE settings SET value = CAST(value AS INTEGER) + 1 WHERE key = 'n'")

				return execErr
			}))
		})
	}

	wg.Wait()

	var value string
	require.NoError(t, s.Read().QueryRowContext(t.Context(),
		"SELECT value FROM settings WHERE key = 'n'").Scan(&value))
	assert.Equal(t, "20", value)
}

func TestMigrationUpgradeBacksUp(t *testing.T) {
	t.Parallel()

	path := awkwardPath(t)
	v1 := "CREATE TABLE things (id INTEGER PRIMARY KEY, name TEXT NOT NULL) STRICT;"
	v2 := "ALTER TABLE things ADD COLUMN note TEXT;"

	s, err := Open(t.Context(), path, Options{Migrations: migrationsFS(v1)})
	require.NoError(t, err)
	require.NoError(t, s.Write(t.Context(), func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(t.Context(), "INSERT INTO things (name) VALUES ('kept')")

		return execErr
	}))
	require.NoError(t, s.Close())

	backups, err := filepath.Glob(path + ".v*.bak")
	require.NoError(t, err)
	assert.Empty(t, backups, "a fresh database is not backed up")

	s, err = Open(t.Context(), path, Options{Migrations: migrationsFS(v1, v2)})
	require.NoError(t, err)

	defer s.Close()

	assert.Equal(t, "2", pragma(t, s.writer, "user_version"))

	var name string
	require.NoError(t, s.Read().QueryRowContext(t.Context(),
		"SELECT name FROM things WHERE note IS NULL").Scan(&name))
	assert.Equal(t, "kept", name)

	backups, err = filepath.Glob(path + ".v1-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1, "the old schema is backed up before upgrading")

	old, err := Open(t.Context(), backups[0], Options{Migrations: migrationsFS(v1)})
	require.NoError(t, err)
	require.NoError(t, old.Close())
}

func TestMigrationErrors(t *testing.T) {
	t.Parallel()

	good := "CREATE TABLE a (id INTEGER PRIMARY KEY) STRICT;"

	t.Run("newer schema is refused", func(t *testing.T) {
		t.Parallel()

		path := awkwardPath(t)

		s, err := Open(t.Context(), path, Options{Migrations: migrationsFS(
			good, "CREATE TABLE b (id INTEGER PRIMARY KEY) STRICT;",
		)})
		require.NoError(t, err)
		require.NoError(t, s.Close())

		_, err = Open(t.Context(), path, Options{Migrations: migrationsFS(good)})
		require.ErrorIs(t, err, ErrNewerSchema)
	})

	t.Run("failed step rolls back", func(t *testing.T) {
		t.Parallel()

		path := awkwardPath(t)

		_, err := Open(t.Context(), path, Options{Migrations: migrationsFS(good, "NOT SQL")})
		require.Error(t, err)

		s, err := Open(t.Context(), path, Options{Migrations: migrationsFS(good)})
		require.NoError(t, err)

		defer s.Close()

		assert.Equal(t, "1", pragma(t, s.writer, "user_version"))
	})

	tests := []struct {
		files fstest.MapFS
		name  string
	}{
		{name: "gap", files: fstest.MapFS{
			"0001_a.sql": {Data: []byte(good)},
			"0003_c.sql": {Data: []byte(good)},
		}},
		{name: "no prefix", files: fstest.MapFS{"init.sql": {Data: []byte(good)}}},
		{name: "bad prefix", files: fstest.MapFS{"first_a.sql": {Data: []byte(good)}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Open(t.Context(), awkwardPath(t), Options{Migrations: tt.files})
			require.ErrorIs(t, err, ErrBadMigration)
		})
	}
}

func TestOpenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := Open(ctx, awkwardPath(t), Options{})
	require.ErrorIs(t, err, context.Canceled)
}

func TestEmbeddedMigrationsAreValid(t *testing.T) {
	t.Parallel()

	sub, err := os.ReadDir("migrations")
	require.NoError(t, err)

	steps, err := loadMigrations(os.DirFS("migrations"))
	require.NoError(t, err)
	assert.Len(t, steps, len(sub))
}
