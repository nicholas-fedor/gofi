// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/instance"
)

// TestOpen covers that a session creates its database in the data directory, holds the
// instance lock until closed, and loads settings with their defaults.
func TestOpen(t *testing.T) {
	t.Parallel()

	data := filepath.Join(t.TempDir(), "data dir")

	sess, err := Open(t.Context(), data)
	require.NoError(t, err)

	assert.Equal(t, data, sess.Dirs.Data)

	_, err = os.Stat(filepath.Join(data, "gofi.db"))
	require.NoError(t, err)

	_, err = Open(t.Context(), data)
	require.ErrorIs(t, err, instance.ErrAlreadyRunning, "one session per data directory")

	rate, err := sess.Settings.Int(t.Context(), "audio.sample_rate")
	require.NoError(t, err)
	assert.Equal(t, 44100, rate)

	require.NoError(t, sess.Close())

	again, err := Open(t.Context(), data)
	require.NoError(t, err)
	require.NoError(t, again.Close())
}

// TestOpenReleasesLockWhenStoreFails covers that a store that fails to open releases the
// instance lock, so a later Open succeeds.
func TestOpenReleasesLockWhenStoreFails(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(data, "gofi.db"), 0o700))

	_, err := Open(t.Context(), data)
	require.Error(t, err)

	require.NoError(t, os.Remove(filepath.Join(data, "gofi.db")))

	sess, err := Open(t.Context(), data)
	require.NoError(t, err, "a failed open does not leave the lock held")
	require.NoError(t, sess.Close())
}
