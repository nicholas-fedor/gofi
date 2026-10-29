// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExpandPaths covers these cases:
//   - files kept as given.
//   - folders standing for their audio files in name order.
//   - a leading ~ resolving to the home directory.
//   - the failures.
func TestExpandPaths(t *testing.T) {
	t.Parallel()

	music := t.TempDir()
	for _, name := range []string{"b/2.flac", "b/1.mp3", "b/cover.jpg", "a.wav", "notes.txt"} {
		path := filepath.Join(music, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}

	got, err := expandPaths([]string{filepath.Join(music, "notes.txt"), filepath.Join(music, "b")})
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(music, "notes.txt"),
		filepath.Join(music, "b", "1.mp3"),
		filepath.Join(music, "b", "2.flac"),
	}, got, "a named file is kept and a folder lists its audio")

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	tilde, err := absolute("~/x.flac")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "x.flac"), tilde)

	_, err = expandPaths([]string{filepath.Join(music, "missing.flac")})
	require.ErrorIs(t, err, os.ErrNotExist)

	empty := t.TempDir()
	_, err = expandPaths([]string{empty})
	require.ErrorIs(t, err, errNoAudio)
}
