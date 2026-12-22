// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// errAbort is the error a write callback returns to force a rollback.
var errAbort = errors.New("abort")

// TestOpenCreatesDatabaseAtExactPath covers Open on a path that needs URI escaping:
//   - the file is created at the literal path.
//   - the folder gets mode 0700.
//   - the writer runs in WAL mode with foreign keys and NORMAL sync.
//   - every embedded migration is applied.
func TestOpenCreatesDatabaseAtExactPath(t *testing.T) {
	t.Parallel()

	path := awkwardPath(t)

	s, err := Open(t.Context(), path, Options{})
	require.NoError(t, err)

	defer s.Close()

	_, err = os.Stat(path)
	require.NoError(t, err, "the file is created at the literal path, not a URI-mangled one")
	assert.Equal(t, path, s.path)

	info, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	dirstest.AssertMode(t, dirMode, info)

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

// TestReadPoolRejectsWrites covers the read pool, which is opened read-only and so refuses an
// INSERT.
func TestReadPoolRejectsWrites(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	defer s.Close()

	_, err = s.Read().ExecContext(t.Context(),
		"INSERT INTO settings (key, value, updated_at) VALUES ('a', 'b', 0)")
	require.Error(t, err)
}

// TestHardened covers the settings on every connection. The readers and the writer trust no schema,
// and the writer refuses to write the schema itself even with writable_schema on.
func TestHardened(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	defer s.Close()

	var trusted int

	require.NoError(t, s.Read().QueryRowContext(t.Context(), "PRAGMA trusted_schema").Scan(&trusted))
	assert.Zero(t, trusted, "the readers trust no schema")

	err = s.Write(t.Context(), func(tx *sql.Tx) error {
		scanErr := tx.QueryRowContext(t.Context(), "PRAGMA trusted_schema").Scan(&trusted)
		if scanErr != nil {
			return scanErr
		}

		_, execErr := tx.ExecContext(t.Context(), "PRAGMA writable_schema = ON")
		if execErr != nil {
			return execErr
		}

		_, execErr = tx.ExecContext(t.Context(), "UPDATE sqlite_schema SET sql = sql WHERE name = 'settings'")

		return execErr
	})
	require.Error(t, err, "defensive mode refuses a write to the schema")
	assert.Zero(t, trusted, "the writer trusts no schema")
}

// TestWrite covers Write committing a successful transaction and rolling back one whose callback
// returns an error, which Write passes back.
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

// TestView covers View reading in one snapshot, in which a write that commits while the read runs
// shows only in the next, and passing the read's failure back.
func TestView(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	defer s.Close()

	count := func(tx *sql.Tx) int {
		var n int

		require.NoError(t, tx.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM settings").Scan(&n))

		return n
	}

	require.NoError(t, s.View(t.Context(), func(tx *sql.Tx) error {
		before := count(tx)

		require.NoError(t, s.Write(t.Context(), func(w *sql.Tx) error {
			_, execErr := w.ExecContext(t.Context(), "INSERT INTO settings (key, value, updated_at) VALUES ('k', 'v', 0)")

			return execErr
		}))

		assert.Equal(t, before, count(tx), "the read keeps its snapshot")

		return nil
	}))

	require.NoError(t, s.View(t.Context(), func(tx *sql.Tx) error {
		assert.Equal(t, 1, count(tx), "the next read sees the write")

		return nil
	}))

	require.ErrorIs(t, s.View(t.Context(), func(*sql.Tx) error { return errAbort }), errAbort)
}

// TestConcurrentWritesSerialize covers 20 concurrent read-modify-write transactions, which Write
// serializes so no increment is lost.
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

// TestOpenCanceled covers Open with an already canceled context, which returns [context.Canceled].
func TestOpenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := Open(ctx, awkwardPath(t), Options{})
	require.ErrorIs(t, err, context.Canceled)
}

// TestDSN covers the connection string of a path, which has three slashes before a Windows drive and
// encodes the characters a URI gives a meaning.
func TestDSN(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "file:///C:/Users/me/gofi.db?mode=ro", dsn("C:/Users/me/gofi.db", "mode=ro"))
	assert.Equal(t, "file:///home/me/a%20%231%20%3F/gofi.db?mode=ro", dsn("/home/me/a #1 ?/gofi.db", "mode=ro"))
}
