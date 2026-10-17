// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package authcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// errTestNoAnswer is what the test asker returns when it runs out of answers.
var errTestNoAnswer = errors.New("no answer")

// answers returns an asker that gives each answer in turn.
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

// openSession opens a session in a fresh data directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
func openSession(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	return sess
}

// options returns Init options with keyring, answers and a cheap work factor.
//
// Parameters:
//   - keyring: the keyring store.
//   - replies: the passphrase answers.
//
// Returns:
//   - *Options: the options.
func options(keyring secrets.Store, replies ...string) *Options {
	return &Options{Keyring: keyring, Ask: answers(replies...), File: secrets.FileOptions{WorkFactor: 10}}
}

// TestInitKeyring covers choosing a keyring that answers, and refusing one that does not while
// pointing at the file backend.
func TestInitKeyring(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	keyring := secretstest.NewMemory()

	var out bytes.Buffer
	require.NoError(t, Init(t.Context(), &out, sess, secrets.BackendKeyring, options(keyring)))
	assert.Equal(t, "Credentials are stored in the OS keyring.\n", out.String())

	keyring.SetDown(true)

	err := Init(t.Context(), &out, sess, secrets.BackendKeyring, options(keyring))
	require.ErrorIs(t, err, secrets.ErrUnavailable)
	assert.Contains(t, err.Error(), "--backend file")
}

// TestInitFile covers creating the secrets file, which Status then reports, and the refusals
// for a mismatched passphrase, an existing file and an unknown backend.
func TestInitFile(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	keyring := secretstest.NewMemory()

	var out bytes.Buffer

	require.ErrorIs(t, Init(t.Context(), &out, sess, secrets.BackendFile, options(keyring, "a", "b")), session.ErrPassphraseMismatch)
	require.ErrorIs(t, Init(t.Context(), &out, sess, secrets.BackendFile, options(keyring)), errTestNoAnswer)
	require.ErrorIs(t, Init(t.Context(), &out, sess, secrets.BackendFile, options(keyring, "a")), errTestNoAnswer)

	out.Reset()
	require.NoError(t, Init(t.Context(), &out, sess, secrets.BackendFile, options(keyring, "pw", "pw")))
	assert.Equal(t, "Credentials are stored in "+sess.Dirs.SecretsFile()+".\n", out.String())

	err := Init(t.Context(), &out, sess, secrets.BackendFile, options(keyring, "pw", "pw"))
	require.ErrorIs(t, err, secrets.ErrFileExists)

	require.ErrorIs(t, Init(t.Context(), &out, sess, "paper", options(keyring)), secrets.ErrUnknownBackend)

	out.Reset()
	require.NoError(t, Status(t.Context(), &out, sess, keyring))
	assert.Equal(t, "backend  file\nstore    "+sess.Dirs.SecretsFile()+" (mode 0600)\n", out.String())

	require.NoError(t, os.Remove(sess.Dirs.SecretsFile()))

	out.Reset()
	require.ErrorIs(t, Status(t.Context(), &out, sess, keyring), secrets.ErrNoFile)
	assert.Contains(t, out.String(), "(missing)")
}

// TestStatusKeyring covers Status reporting the default keyring backend, and failing when the
// keyring does not answer.
func TestStatusKeyring(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	keyring := secretstest.NewMemory()

	var out bytes.Buffer
	require.NoError(t, Status(t.Context(), &out, sess, keyring))
	assert.Equal(t, "backend  keyring\nstore    OS keyring\n", out.String())

	keyring.SetDown(true)
	require.ErrorIs(t, Status(t.Context(), &out, sess, keyring), secrets.ErrUnavailable)
}

// TestStatusReadOnly covers Status on the read-only session auth status opens, for a data
// directory gofi has not opened yet: it reports the default keyring backend and creates nothing.
func TestStatusReadOnly(t *testing.T) {
	t.Parallel()

	data := filepath.Join(t.TempDir(), "fresh")

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, Status(t.Context(), &out, sess, secretstest.NewMemory()))
	assert.Equal(t, "backend  keyring\nstore    OS keyring\n", out.String())

	require.NoError(t, sess.Close())
	assert.NoDirExists(t, data, "the status creates nothing")
}

// TestStatusOutdated covers Status on the session auth status opens for a database an older gofi
// wrote, with no gofi running: opening it migrates the database under the instance lock, backing
// the old schema up, and the status reads the backend from it.
func TestStatusOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	var out bytes.Buffer
	require.NoError(t, Status(t.Context(), &out, sess, secretstest.NewMemory()))
	assert.Equal(t, "backend  keyring\nstore    OS keyring\n", out.String())
	assert.Len(t, storetest.Backups(t, path, version), 1, "the migration backs the old schema up")
}
