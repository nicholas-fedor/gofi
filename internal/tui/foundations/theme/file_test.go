// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReadCapped covers reading a theme file, one larger than gofi reads, and one that is not
// there.
func TestReadCapped(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	small := filepath.Join(dir, "small.toml")
	require.NoError(t, os.WriteFile(small, []byte("name = \"Small\"\n"), 0o600))

	data, err := ReadCapped(small)
	require.NoError(t, err)
	assert.Equal(t, []byte("name = \"Small\"\n"), data)

	large := filepath.Join(dir, "large.toml")
	require.NoError(t, os.WriteFile(large, make([]byte, maxFileSize+1), 0o600))

	_, err = ReadCapped(large)
	require.ErrorIs(t, err, errTooLarge)

	_, err = ReadCapped(filepath.Join(dir, "missing.toml"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

// TestExpandHome covers a path in the home directory, whose ~ the directory replaces, and an
// absolute path, which stays as it is.
func TestExpandHome(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	path, err := ExpandHome(homePrefix + "themes/mine.toml")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "themes", "mine.toml"), path)

	path, err = ExpandHome(filepath.FromSlash(homePrefix) + "mine.toml")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "mine.toml"), path)

	path, err = ExpandHome("/abs/path")
	require.NoError(t, err)
	assert.Equal(t, "/abs/path", path)
}
