// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// newLibrary copies the fixture tree to a temporary folder and opens an empty store.
func newLibrary(t *testing.T) (*store.Store, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "music"))))

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db, root
}

// scan runs one full scan of roots against db and fails the test on a scan error.
func scan(t *testing.T, db *store.Store, roots ...string) Result {
	t.Helper()

	res, err := NewScanner(db).Scan(t.Context(), roots)
	require.NoError(t, err)

	return res
}
