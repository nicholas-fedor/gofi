// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestStatusKeyring covers the status reporting the default keyring backend, and failing when the
// keyring does not answer.
func TestStatusKeyring(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	keyring := secretstest.NewMemory()

	var out bytes.Buffer
	require.NoError(t, showStatus(t.Context(), &out, sess, keyring))
	assert.Equal(t, "backend  keyring\nstore    OS keyring\n", out.String())

	keyring.SetDown(true)
	require.ErrorIs(t, showStatus(t.Context(), &out, sess, keyring), secrets.ErrUnavailable)
}

// TestStatusReadOnly covers the status on the read-only session auth status opens, for a data
// directory gofi has not opened yet: it reports the default keyring backend and creates nothing.
func TestStatusReadOnly(t *testing.T) {
	t.Parallel()

	data := filepath.Join(t.TempDir(), "fresh")

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, showStatus(t.Context(), &out, sess, secretstest.NewMemory()))
	assert.Equal(t, "backend  keyring\nstore    OS keyring\n", out.String())

	require.NoError(t, sess.Close())
	assert.NoDirExists(t, data, "the status creates nothing")
}

// TestStatusOutdated covers the status on the session auth status opens for a database an older gofi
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
	require.NoError(t, showStatus(t.Context(), &out, sess, secretstest.NewMemory()))
	assert.Equal(t, "backend  keyring\nstore    OS keyring\n", out.String())
	assert.Len(t, storetest.Backups(t, path, version), 1, "the migration backs the old schema up")
}
