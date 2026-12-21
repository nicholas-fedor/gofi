// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCreatePrivate covers a missing database being created empty, and an existing one being left
// as it is.
func TestCreatePrivate(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.db")

	require.NoError(t, createPrivate(path))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Zero(t, info.Size())

	require.NoError(t, os.WriteFile(path, []byte("kept"), fileMode))
	require.NoError(t, createPrivate(path))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "kept", string(data), "an existing database is not touched")

	require.Error(t, createPrivate(filepath.Join(path, "below-a-file.db")))
}

// TestBackupsOf covers the backups of a database being found by name. Other files, a directory with
// a backup's name, and the backups of another database are passed over.
func TestBackupsOf(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "gofi [1].db")

	for _, name := range []string{
		"gofi [1].db.v1-20260101T000000.bak", "gofi [1].db.v12-20260102T000000.bak", "gofi [1].db-wal",
		"other.db.v1-20260101T000000.bak", "gofi [1].db.v1.txt",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, fileMode))
	}

	require.NoError(t, os.Mkdir(filepath.Join(dir, "gofi [1].db.v2-20260103T000000.bak"), dirMode))

	backups, err := backupsOf(path)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		filepath.Join(dir, "gofi [1].db.v1-20260101T000000.bak"), filepath.Join(dir, "gofi [1].db.v12-20260102T000000.bak"),
	}, backups)

	_, err = backupsOf(filepath.Join(dir, "missing", "gofi.db"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}

// TestBackupRefusesExisting covers a backup refusing to write over a file that exists, which it
// leaves alone. It also covers a failed backup leaving no file behind.
func TestBackupRefusesExisting(t *testing.T) {
	t.Parallel()

	s, err := Open(t.Context(), awkwardPath(t), Options{})
	require.NoError(t, err)

	defer s.Close()

	dest := filepath.Join(t.TempDir(), "copy.db")
	require.NoError(t, os.WriteFile(dest, []byte("kept"), fileMode))

	require.ErrorIs(t, s.Backup(t.Context(), dest), fs.ErrExist)

	data, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, "kept", string(data))

	require.NoError(t, s.writer.Close())

	failed := filepath.Join(t.TempDir(), "failed.db")
	require.Error(t, s.Backup(t.Context(), failed))

	_, err = os.Stat(failed)
	require.ErrorIs(t, err, fs.ErrNotExist, "the failed backup's file is removed")

	require.NoError(t, removeFailed(failed), "a backup file that is gone already is fine")
}
