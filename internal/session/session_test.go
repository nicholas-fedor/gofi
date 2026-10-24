// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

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

	rate, err := sess.Settings.SampleRate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, settings.SampleRateAuto, rate)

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

// TestSecrets covers reading the backend the settings name and opening its store: the file store
// asks for its passphrase and fails closed when the file is missing or the passphrase is wrong.
func TestSecrets(t *testing.T) {
	t.Parallel()

	sess, err := Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	ctx := t.Context()
	answer := func(reply string) secrets.Asker {
		return func(string) secrets.Prompter {
			return func(context.Context) (secrets.Secret, error) { return secrets.New(reply), nil }
		}
	}

	backend, err := sess.Backend(ctx)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendKeyring, backend)

	_, err = sess.Settings.Set(ctx, "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	backend, err = sess.Backend(ctx)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend)

	_, err = sess.Secrets(ctx, answer("pw"))
	require.ErrorIs(t, err, secrets.ErrNoFile)

	require.NoError(t, secrets.CreateFile(sess.Dirs.SecretsFile(), secrets.New("pw"), secrets.FileOptions{WorkFactor: 10}))

	store, err := sess.Secrets(ctx, answer("pw"))
	require.NoError(t, err)
	require.NoError(t, store.Check(ctx))

	_, err = sess.Secrets(ctx, answer("nope"))
	require.ErrorIs(t, err, secrets.ErrWrongPassphrase)
}
