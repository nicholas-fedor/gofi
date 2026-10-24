// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// fileSession opens a session whose settings keep credentials in the secrets file.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Session: the session, closed when the test ends.
func fileSession(t *testing.T) *Session {
	t.Helper()

	sess, err := Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	_, err = sess.Settings.Set(t.Context(), settings.SecretsBackendKey, []string{secrets.BackendFile})
	require.NoError(t, err)

	return sess
}

// TestKeepSecretsInFile covers keeping credentials in a new secrets file, which the flows then
// use in place of a keyring that cannot be reached, a passphrase whose repeat differs, and the
// choice of the file saved in the settings.
func TestKeepSecretsInFile(t *testing.T) {
	t.Parallel()

	sess, err := Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	unreachable := func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	creds := secrets.NewHolder(nil, unreachable, sess.KeepSecretsInFile)
	ctx := t.Context()

	mismatch, _ := answers(t, "one", "two")
	same, _ := answers(t, "board-password", "board-password")

	require.ErrorIs(t, creds.CheckSecrets(ctx), secrets.ErrUnavailable)
	require.ErrorIs(t, creds.KeepSecretsFile(ctx, mismatch), ErrPassphraseMismatch)
	require.NoError(t, creds.KeepSecretsFile(ctx, same))
	require.NoError(t, creds.CheckSecrets(ctx), "the flows use the file from now on")

	backend, err := sess.Backend(ctx)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend)
}

// TestSecretsOnTerminal covers opening the store the settings name before the TUI starts: a
// missing secrets file fails before anything is asked.
func TestSecretsOnTerminal(t *testing.T) {
	t.Parallel()

	sess := fileSession(t)

	_, err := sess.SecretsOnTerminal(t.Context())
	require.ErrorIs(t, err, secrets.ErrNoFile)
}

// TestSecretsWithoutPrompt covers opening the secrets store while the TUI runs: the secrets
// file fails closed, missing or locked, since its passphrase is never asked for on the terminal
// the TUI holds.
func TestSecretsWithoutPrompt(t *testing.T) {
	t.Parallel()

	sess := fileSession(t)

	_, err := sess.SecretsWithoutPrompt(t.Context())
	require.ErrorIs(t, err, secrets.ErrNoFile)

	require.NoError(t, secrets.CreateFile(sess.Dirs.SecretsFile(), secrets.New("pw"), cheapFile))

	_, err = sess.SecretsWithoutPrompt(t.Context())
	require.ErrorIs(t, err, secrets.ErrLocked)
}
