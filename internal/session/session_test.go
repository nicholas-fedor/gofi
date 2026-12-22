// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestOpen covers that a session creates its database in the data directory and holds the instance
// lock until closed, and loads settings with their defaults.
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

	rate, err := sess.Settings.SampleRate(t.Context())
	require.NoError(t, err)
	assert.Zero(t, rate, "auto")

	require.NoError(t, sess.Close())

	again, err := Open(t.Context(), data)
	require.NoError(t, err)
	require.NoError(t, again.Close())
}

// TestOpenReleasesLockWhenStoreFails covers a store that fails to open. The instance lock is
// released, and a later Open succeeds.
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

// TestBackend covers reading where credentials are kept, which is the keyring unless set. It also
// covers recording the secrets file as the choice.
func TestBackend(t *testing.T) {
	t.Parallel()

	sess, err := Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	ctx := t.Context()

	backend, err := sess.Backend(ctx)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendKeyring, backend)

	require.NoError(t, sess.SetBackend(ctx, secrets.BackendFile))

	backend, err = sess.Backend(ctx)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend)

	require.ErrorIs(t, sess.SetBackend(ctx, "vault"), settings.ErrInvalidValue)
}

// TestLogStart covers the start's log lines. They give the data directory and, on systems with file
// modes, the database file that opening the session made readable by the owner only.
func TestLogStart(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gofi.db"), nil, 0o644))

	sess, err := Open(t.Context(), dir)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	var out strings.Builder

	log := zerolog.New(&out)
	sess.LogStart(&log)

	assert.Contains(t, out.String(), fmt.Sprintf(`"data":%q`, sess.Dirs.Data))
	assert.Contains(t, out.String(), "starting")

	if runtime.GOOS != "windows" {
		assert.Contains(t, out.String(), "made the database files readable by the owner only")
	}
}
