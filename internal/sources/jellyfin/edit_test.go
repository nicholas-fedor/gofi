// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestUpdate covers editing a Jellyfin source: a new address that keeps the token is
// checked with it first, a refused token changes nothing, a new sign-in replaces the token, and
// an edit that changes nothing sends nothing.
func TestUpdate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	server := newSignInFake(t, 0)
	db, creds, added := jellyfinFixture(t, "https://jf.example", signInToken)

	unchanged, err := Update(ctx, db, creds, &added, &Edit{Login: nil, URL: added.URL}, nil)
	require.NoError(t, err)
	assert.Equal(t, added, unchanged)

	moved, err := Update(ctx, db, creds, &added, &Edit{Login: nil, URL: server.URL},
		httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, server.URL, moved.URL)
	assert.Equal(t, added.ID, moved.ID)

	_, err = Update(ctx, db, creds, &moved, &Edit{Login: nil, URL: "jf.example"},
		httpx.NewClient())
	require.ErrorIs(t, err, accounts.ErrBadURL)

	require.NoError(t, creds.Set(ctx, secrets.Item(added.ID, FieldToken), secrets.New("revoked")))

	other := newSignInFake(t, 0)

	_, err = Update(ctx, db, creds, &moved, &Edit{Login: nil, URL: other.URL}, httpx.NewClient())
	require.ErrorIs(t, err, ErrBadCredentials, "the server refuses the stored token")

	found, err := accounts.Find(ctx, db, "den")
	require.NoError(t, err)
	assert.Equal(t, server.URL, found.URL, "a refused token changes nothing")

	device, err := Device(&found)
	require.NoError(t, err)
	assert.Equal(t, "device-1", device, "a new sign-in keeps the stored device")

	login, err := LogIn(ctx, other.URL, device, "nick", secrets.New(signInPassword), httpx.NewClient())
	require.NoError(t, err)

	relinked, err := Update(ctx, db, creds, &found, &Edit{Login: &login, URL: ""}, nil)
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, other.URL, relinked.URL)
	assert.Equal(t, "device-1", relinked.Extra[ExtraDevice])

	token, err := creds.Get(ctx, secrets.Item(added.ID, FieldToken))
	require.NoError(t, err)
	assert.Equal(t, signInToken, token.Reveal())
}

// TestDevice covers an account that records no device getting a new one.
func TestDevice(t *testing.T) {
	t.Parallel()

	device, err := Device(&accounts.Account{Extra: map[string]string{}})
	require.NoError(t, err)
	assert.Contains(t, device, "gofi-")
}
