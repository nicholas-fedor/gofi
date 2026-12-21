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
	"github.com/nicholas-fedor/gofi/internal/store"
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
// directory gofi has not opened yet, which reports the default keyring backend and creates nothing.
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

// TestStatusOutdated covers the session auth status opens for a database an older gofi wrote. The
// open refuses and says how to upgrade the database, migrating nothing.
func TestStatusOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	_, err := session.OpenReadOnly(t.Context(), data)
	require.ErrorIs(t, err, store.ErrSchemaOutdated)
	require.ErrorContains(t, err, "start gofi to upgrade the database")
	assert.Empty(t, storetest.Backups(t, path, version), "a read migrates nothing")
}
