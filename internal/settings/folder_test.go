// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExpandFolder covers the folders a path names: a folder that is there, which comes back
// clean and absolute, and a missing path, a file and an empty path, which do not.
func TestExpandFolder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := filepath.Join(dir, "song.flac")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	root, err := ExpandFolder(dir + "/./")
	require.NoError(t, err)
	assert.Equal(t, dir, root)

	_, err = ExpandFolder(filepath.Join(dir, "missing"))
	require.ErrorIs(t, err, fs.ErrNotExist)

	_, err = ExpandFolder(file)
	require.ErrorIs(t, err, ErrNotFolder)

	_, err = ExpandFolder("")
	require.ErrorIs(t, err, ErrInvalidValue)
}
