// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// replies returns an asker that gives each reply in turn.
//
// Parameters:
//   - values: the replies.
//
// Returns:
//   - secrets.Asker: the asker.
func replies(values ...string) secrets.Asker {
	return func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			reply := values[0]
			values = values[1:]

			return secrets.New(reply), nil
		}
	}
}

// TestAccountAdminCheckSecrets covers the check opening the store once and keeping it, and an
// admin with no way to open the store.
func TestAccountAdminCheckSecrets(t *testing.T) {
	t.Parallel()

	opened := 0
	admin, _, _ := serverAdmin(t, func(context.Context) (secrets.Store, error) {
		opened++

		return secretstest.NewMemory(), nil
	})

	require.NoError(t, admin.CheckSecrets(t.Context()))
	require.NoError(t, admin.CheckSecrets(t.Context()))
	assert.Equal(t, 1, opened)

	closed, _, _ := serverAdmin(t, nil)
	require.ErrorIs(t, closed.CheckSecrets(t.Context()), secrets.ErrNotOpen)
}

// TestAccountAdminKeepSecretsFile covers keeping credentials in a new secrets file, which the
// flows then use in place of a keyring that cannot be reached, a passphrase whose repeat
// differs, and an admin with no way to keep the file.
func TestAccountAdminKeepSecretsFile(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	admin, _, _ := serverAdmin(t, func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable })
	admin.keepFile = useSecretsFileLater(sess)
	ctx := t.Context()

	require.ErrorIs(t, admin.CheckSecrets(ctx), secrets.ErrUnavailable)
	require.ErrorIs(t, admin.KeepSecretsFile(ctx, replies("one", "two")), session.ErrPassphraseMismatch)
	require.NoError(t, admin.KeepSecretsFile(ctx, replies(designtest.BoardPassword, designtest.BoardPassword)))
	require.NoError(t, admin.CheckSecrets(ctx), "the flows use the file from now on")

	backend, err := sess.Settings.Get(ctx, secretsBackendKey)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend.Text)

	closed, _, _ := serverAdmin(t, nil)
	require.ErrorIs(t, closed.KeepSecretsFile(ctx, replies()), secrets.ErrNotOpen)
}
