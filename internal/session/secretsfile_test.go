// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// cheapFile is the encryption the tests use, cheap to unlock.
var cheapFile = secrets.FileOptions{WorkFactor: 10}

// answers returns an asker that gives each answer in turn, by the label it is asked with, and
// records the labels.
//
// Parameters:
//   - t: the test.
//   - replies: the answers, in order.
//
// Returns:
//   - secrets.Asker: the asker.
//   - *[]string: the labels asked, in order.
func answers(t *testing.T, replies ...string) (secrets.Asker, *[]string) {
	t.Helper()

	var asked []string

	return func(label string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			asked = append(asked, label)
			require.NotEmpty(t, replies, "asked %q with no answer left", label)

			reply := replies[0]
			replies = replies[1:]

			return secrets.New(reply), nil
		}
	}, &asked
}

// openTestSession opens a session in a new data directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Session: the session.
func openTestSession(t *testing.T) *Session {
	t.Helper()

	sess, err := Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	return sess
}

// TestCreateSecretsFile covers creating the secrets file with a passphrase asked twice, the
// store it gives back holding items without asking again, a repeat that differs, and a file
// that is there already. The backend setting stays as it was.
func TestCreateSecretsFile(t *testing.T) {
	t.Parallel()

	sess, ctx := openTestSession(t), t.Context()

	ask, _ := answers(t, "one", "two")
	_, err := sess.CreateSecretsFile(ctx, ask, cheapFile)
	require.ErrorIs(t, err, ErrPassphraseMismatch)

	ask, asked := answers(t, "pw", "pw")
	store, err := sess.CreateSecretsFile(ctx, ask, cheapFile)
	require.NoError(t, err)
	assert.Equal(t, []string{newPassphraseLabel, repeatPassphraseLabel}, *asked)

	require.NoError(t, store.Set(ctx, "item", secrets.New("value")))
	assert.Len(t, *asked, 2, "the new store asks nothing more")

	info, err := os.Stat(sess.Dirs.SecretsFile())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	ask, _ = answers(t, "pw", "pw")
	_, err = sess.CreateSecretsFile(ctx, ask, cheapFile)
	require.ErrorIs(t, err, secrets.ErrFileExists)

	backend, err := sess.Settings.Get(ctx, backendKey)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendKeyring, backend.Text)

	errClosed := errors.New("terminal closed")
	calls := 0
	failing := func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			calls++
			if calls%2 == 0 {
				return secrets.Secret{}, errClosed
			}

			return secrets.New("pw"), nil
		}
	}

	fresh := openTestSession(t)

	_, err = fresh.CreateSecretsFile(ctx, failing, cheapFile)
	require.ErrorIs(t, err, errClosed, "the repeat fails")

	calls = 1
	_, err = fresh.UseSecretsFile(ctx, failing, cheapFile)
	require.ErrorIs(t, err, errClosed, "the first prompt fails")
}

// TestUseSecretsFile covers choosing the secrets file: with none there it is created with a new
// passphrase, with one there its passphrase unlocks it, and either way the backend setting
// names the file. A wrong passphrase leaves the setting as it was.
func TestUseSecretsFile(t *testing.T) {
	t.Parallel()

	created, ctx := openTestSession(t), t.Context()

	ask, asked := answers(t, "pw", "pw")
	store, err := created.UseSecretsFile(ctx, ask, cheapFile)
	require.NoError(t, err)
	assert.Equal(t, []string{newPassphraseLabel, repeatPassphraseLabel}, *asked)
	require.NoError(t, store.Check(ctx))

	backend, err := created.Settings.Get(ctx, backendKey)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend.Text)

	unlocked := openTestSession(t)
	require.NoError(t, secrets.CreateFile(unlocked.Dirs.SecretsFile(), secrets.New("pw"), cheapFile))

	ask, _ = answers(t, "wrong")
	_, err = unlocked.UseSecretsFile(ctx, ask, cheapFile)
	require.ErrorIs(t, err, secrets.ErrWrongPassphrase)

	backend, err = unlocked.Settings.Get(ctx, backendKey)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendKeyring, backend.Text)

	ask, asked = answers(t, "pw")
	_, err = unlocked.UseSecretsFile(ctx, ask, cheapFile)
	require.NoError(t, err)
	assert.Equal(t, []string{passphraseLabel}, *asked)

	backend, err = unlocked.Settings.Get(ctx, backendKey)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend.Text)
}
