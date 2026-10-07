// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOpenWritesAtLevel covers that the logger writes JSON at or above its level only, to a
// file with private permissions.
func TestOpenWritesAtLevel(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.log")

	logger, closer, err := Open(path, "info")
	require.NoError(t, err)

	logger.Debug().Msg("hidden")
	logger.Info().Str("track", "Angel").Msg("playing")
	require.NoError(t, closer.Close())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"track":"Angel"`)
	assert.NotContains(t, string(data), "hidden")

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(fileMode), info.Mode().Perm())
}

// TestOpenRotatesLargeLogs covers that Open moves a log over the size limit aside and starts a
// fresh one.
func TestOpenRotatesLargeLogs(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.log")
	require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte("x"), maxSize+1), 0o600))

	_, closer, err := Open(path, "info")
	require.NoError(t, err)
	require.NoError(t, closer.Close())

	old, err := os.Stat(path + ".1")
	require.NoError(t, err)
	assert.Equal(t, int64(maxSize+1), old.Size())

	fresh, err := os.Stat(path)
	require.NoError(t, err)
	assert.Zero(t, fresh.Size())
}

// TestOpenErrors covers that Open rejects an unknown level and a missing directory.
func TestOpenErrors(t *testing.T) {
	t.Parallel()

	_, _, err := Open(filepath.Join(t.TempDir(), "gofi.log"), "loud")
	require.Error(t, err)

	_, _, err = Open(filepath.Join(t.TempDir(), "missing", "gofi.log"), "info")
	require.Error(t, err)
}
