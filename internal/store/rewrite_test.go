// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"bytes"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRewrite covers rewriting the database after a write that removed a secret. The update leaves
// the old value in the free space of its page. Once the file is rewritten and its log truncated,
// neither the database file nor the log holds the secret's bytes. That holds while the store is
// still open, before closing it could checkpoint anything.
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
