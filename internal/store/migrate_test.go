// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// migrationsFS returns an in-memory migrations folder with one numbered file per step, in order.
//
// Parameters:
//   - steps: the SQL of each step.
//
// Returns:
//   - fstest.MapFS: the folder.
func migrationsFS(steps ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for i, body := range steps {
		files[fmt.Sprintf("%04d_step.sql", i+1)] = &fstest.MapFile{Data: []byte(body)}
	}

	return files
}

// TestMigrationUpgradeBacksUp covers upgrading an existing database:
//   - a fresh database is not backed up.
//   - the upgrade keeps existing rows.
//   - the old schema is saved to a backup that still opens at its version.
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

// TestMigrationErrors covers the migrations Open refuses. Those are a database newer than the known
// steps, a failing step that rolls back, and migration files numbered wrong.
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

	// tests lists migration folders whose files are numbered wrong, which wrap ErrBadMigration.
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
			require.ErrorIs(t, err, errBadMigration)
		})
	}
}

// TestEmbeddedMigrationsAreValid covers loading the embedded migrations folder, which yields one
// step per file.
func TestEmbeddedMigrationsAreValid(t *testing.T) {
	t.Parallel()

	sub, err := os.ReadDir("migrations")
	require.NoError(t, err)

	steps, err := loadMigrations(os.DirFS("migrations"))
	require.NoError(t, err)
	assert.Len(t, steps, len(sub))
}

// TestMostlyFree covers the threshold for compacting. The cases are an empty database, exactly a
// quarter of the pages free, one page under a quarter, and every page free.
func TestMostlyFree(t *testing.T) {
	t.Parallel()

	// tests lists each page count and whether it meets the threshold.
	tests := []struct {
		// name names the case.
		name string
		// free is the number of free pages.
		free int64
		// total is the number of pages.
		total int64
		// want is whether the counts meet the threshold.
		want bool
	}{
		{name: "no pages", free: 0, total: 0, want: false},
		{name: "none free", free: 0, total: 100, want: false},
		{name: "just under a quarter", free: 24, total: 100, want: false},
		{name: "a quarter", free: 25, total: 100, want: true},
		{name: "every page", free: 100, total: 100, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, mostlyFree(tt.free, tt.total))
		})
	}
}

// TestOpenCompacts covers Open rewriting a database whose deleted rows left at least a quarter of
// its pages free. The rewrite leaves none free and shrinks it. It also covers Open leaving one with
// fewer free pages as it is.
func TestOpenCompacts(t *testing.T) {
	t.Parallel()

	blobs := migrationsFS("CREATE TABLE blobs (id INTEGER PRIMARY KEY, data BLOB NOT NULL) STRICT;")

	// tests lists how many of the 200 rows each case deletes, and whether Open then compacts.
	tests := []struct {
		// name names the case.
		name string
		// deleted is how many rows are deleted before reopening.
		deleted int
		// compacts is whether reopening rewrites the database.
		compacts bool
	}{
		{name: "most rows deleted", deleted: 200, compacts: true},
		{name: "few rows deleted", deleted: 10, compacts: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "gofi.db")

			s, err := Open(t.Context(), path, Options{Migrations: blobs})
			require.NoError(t, err)
			require.NoError(t, s.Write(t.Context(), func(tx *sql.Tx) error {
				// Each row fills about a page, so deleting rows frees about as many pages.
				_, execErr := tx.ExecContext(t.Context(), `
					WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 200)
					INSERT INTO blobs (id, data) SELECT i, zeroblob(3000) FROM n`)
				if execErr != nil {
					return execErr
				}

				_, execErr = tx.ExecContext(t.Context(), "DELETE FROM blobs WHERE id <= ?", tt.deleted)

				return execErr
			}))

			free, pages := pragma(t, s.writer, "freelist_count"), pragma(t, s.writer, "page_count")
			require.NotEqual(t, "0", free)
			require.NoError(t, s.Close())

			s, err = Open(t.Context(), path, Options{Migrations: blobs})
			require.NoError(t, err)

			defer s.Close()

			if !tt.compacts {
				assert.Equal(t, free, pragma(t, s.writer, "freelist_count"), "the free pages stay")
				assert.Equal(t, pages, pragma(t, s.writer, "page_count"))

				return
			}

			assert.Equal(t, "0", pragma(t, s.writer, "freelist_count"), "no page stays free")

			info, err := os.Stat(path)
			require.NoError(t, err)
			assert.Less(t, info.Size(), int64(50*4096), "the file shrinks at once")
		})
	}
}

// TestCompactClosed covers compact failing on a closed database.
func TestCompactClosed(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{Migrations: migrationsFS("SELECT 1;")})
	require.NoError(t, err)
	require.NoError(t, s.Close())

	require.Error(t, s.compact(t.Context()))
}

// TestRewrite covers rewriting the database after a write that removed a secret.
//
// The update leaves the old value in the free space of its page. Once the file is rewritten and its
// log truncated, the secret's bytes are gone from the database file and from the log. They are gone
// while the store is still open, before closing it could checkpoint anything.
func TestRewrite(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "gofi.db")
	secret := []byte("tok-5f1c9e2a7d3b4c60")
	migrations := fstest.MapFS{
		"0001_notes.sql": {Data: []byte(`CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL) STRICT;`)},
	}

	db, err := Open(ctx, path, Options{Migrations: migrations})
	require.NoError(t, err)

	defer db.Close()

	write := func(statement string, args ...any) {
		require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, statement, args...)

			return execErr
		}))
	}

	write(`INSERT INTO notes (id, body) VALUES (1, ?)`, "https://feeds.example/show?auth="+string(secret))
	write(`UPDATE notes SET body = 'https://feeds.example/show, a longer value that moves the row' WHERE id = 1`)

	require.NoError(t, db.Rewrite(ctx))

	for _, file := range []string{path, path + "-wal"} {
		data, readErr := os.ReadFile(file)
		if errors.Is(readErr, fs.ErrNotExist) {
			continue
		}

		require.NoError(t, readErr)
		assert.False(t, bytes.Contains(data, secret), "%s no longer holds the secret", filepath.Base(file))
	}

	var body string

	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT body FROM notes WHERE id = 1`).Scan(&body))
	assert.Contains(t, body, "a longer value", "the rows there are stay")
}

// TestRewriteReadOnly covers a read-only store, which rewrites nothing.
func TestRewriteReadOnly(t *testing.T) {
	t.Parallel()

	db, err := OpenEmpty(t.Context())
	require.NoError(t, err)

	defer db.Close()

	require.ErrorIs(t, db.Rewrite(t.Context()), ErrReadOnly)
}
