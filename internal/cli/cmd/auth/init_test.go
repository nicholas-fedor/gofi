// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"bytes"
	"context"
	"errors"
	"os"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
)

// errTestNoAnswer is what the test asker returns when it runs out of answers.
var errTestNoAnswer = errors.New("no answer")

// answers returns an asker that gives the answers one at a time, in order.
//
// Parameters:
//   - replies: the answers.
//
// Returns:
//   - secrets.Asker: the asker.
func answers(replies ...string) secrets.Asker {
	next := 0

	return func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			if next >= len(replies) {
				return secrets.Secret{}, errTestNoAnswer
			}

			next++

			return secrets.New(replies[next-1]), nil
		}
	}
}

// storesOf returns what auth init opens the stores through, with keyring, answers, and a cheap work
// factor.
//
// Parameters:
//   - keyring: the keyring store.
//   - replies: the passphrase answers.
//
// Returns:
//   - *stores: the stores.
func storesOf(keyring secrets.Store, replies ...string) *stores {
	return &stores{keyring: keyring, ask: answers(replies...), file: secrets.FileOptions{WorkFactor: 10}}
}

// TestInitKeyring covers choosing a keyring that answers, and refusing one that does not while
// pointing at the file backend.
func TestInitKeyring(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	keyring := secretstest.NewMemory()

	var out bytes.Buffer
	require.NoError(t, chooseBackend(t.Context(), &out, sess, secrets.BackendKeyring, storesOf(keyring)))
	assert.Equal(t, "Credentials are stored in the OS keyring.\n", out.String())

	keyring.SetDown(true)

	err := chooseBackend(t.Context(), &out, sess, secrets.BackendKeyring, storesOf(keyring))
	require.ErrorIs(t, err, secrets.ErrUnavailable)
	assert.Contains(t, err.Error(), "--backend file")
}

// TestInitFile covers creating the secrets file, which auth status then reports. It also covers the
// refusals for a mismatched passphrase, an existing file, and an unknown backend.
func TestInitFile(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	keyring := secretstest.NewMemory()

	var out bytes.Buffer

	require.ErrorIs(t, chooseBackend(t.Context(), &out, sess, secrets.BackendFile, storesOf(keyring, "a", "b")), secrets.ErrPassphraseMismatch)
	require.ErrorIs(t, chooseBackend(t.Context(), &out, sess, secrets.BackendFile, storesOf(keyring)), errTestNoAnswer)
	require.ErrorIs(t, chooseBackend(t.Context(), &out, sess, secrets.BackendFile, storesOf(keyring, "a")), errTestNoAnswer)

	out.Reset()
	require.NoError(t, chooseBackend(t.Context(), &out, sess, secrets.BackendFile, storesOf(keyring, "pw", "pw")))
	assert.Equal(t, "Credentials are stored in "+sess.Dirs.SecretsFile()+".\n", out.String())

	err := chooseBackend(t.Context(), &out, sess, secrets.BackendFile, storesOf(keyring, "pw", "pw"))
	require.ErrorIs(t, err, secrets.ErrFileExists)

	require.ErrorIs(t, chooseBackend(t.Context(), &out, sess, "paper", storesOf(keyring)), secrets.ErrUnknownBackend)

	out.Reset()
	require.NoError(t, showStatus(t.Context(), &out, sess, keyring))

	kept := sess.Dirs.SecretsFile()
	if runtime.GOOS != "windows" {
		kept += " (mode 0600)"
	}

	assert.Equal(t, "backend  file\nstore    "+kept+"\n", out.String())

	require.NoError(t, os.Remove(sess.Dirs.SecretsFile()))

	out.Reset()
	require.ErrorIs(t, showStatus(t.Context(), &out, sess, keyring), secrets.ErrNoFile)
	assert.Contains(t, out.String(), "(missing)")
}
