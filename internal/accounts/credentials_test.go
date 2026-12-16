// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestCredentials covers a source's credentials in the secrets store:
//   - they are stored under items named by the source's ID, in one write.
//   - they read back by field name.
//   - a field the store does not hold matches a sign-in failure.
//   - they are deleted in one write.
//   - a source with no credential fields makes no call to the store, which may then be nil.
func TestCredentials(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	creds := secretstest.NewMemory()
	acct := &Account{Name: "home", ID: 7, Fields: []string{"salt", "token"}}

	require.NoError(t, storeCredentials(ctx, creds, acct.ID, map[string]secrets.Secret{
		"token": secrets.New("t"), "salt": secrets.New("s"),
	}))
	assert.Equal(t, 1, creds.Writes())
	assert.Equal(t, "t", creds.Items()["source/7/token"].Reveal())

	values, err := credentials(ctx, creds, acct)
	require.NoError(t, err)
	assert.Equal(t, "s", values["salt"].Reveal())

	missing := &Account{Name: "home", ID: 7, Fields: []string{"apikey"}}
	_, err = credentials(ctx, creds, missing)
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorIs(t, err, secrets.ErrNotFound)

	require.NoError(t, deleteCredentials(ctx, creds, acct.ID, acct.Fields))
	assert.Equal(t, 2, creds.Writes())
	assert.Empty(t, creds.Items())

	require.NoError(t, storeCredentials(ctx, nil, acct.ID, nil), "no fields reach no store")
	require.NoError(t, deleteCredentials(ctx, nil, acct.ID, nil), "no fields reach no store")
}

// TestNewDeviceID covers the IDs that name gofi's device, which differ each time.
func TestNewDeviceID(t *testing.T) {
	t.Parallel()

	first, err := NewDeviceID()
	require.NoError(t, err)

	second, err := NewDeviceID()
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(first, "gofi-"))
	assert.NotEqual(t, first, second)
}
