// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// TestUpdateJellyfin covers editing a Jellyfin source: a new address that keeps the token is
// checked with it first, a refused token changes nothing, a new sign-in replaces the token, and
// an edit that changes nothing sends nothing.
func TestUpdateJellyfin(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	server := newSignInFake(t, 0)
	db, creds, added := jellyfinFixture(t, "https://jf.example", signInToken)

	unchanged, err := UpdateJellyfin(ctx, db, creds, &added, &JellyfinEdit{Login: nil, URL: added.URL}, nil)
	require.NoError(t, err)
	assert.Equal(t, added, unchanged)

	moved, err := UpdateJellyfin(ctx, db, creds, &added, &JellyfinEdit{Login: nil, URL: server.URL},
		httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, server.URL, moved.URL)
	assert.Equal(t, added.ID, moved.ID)

	_, err = UpdateJellyfin(ctx, db, creds, &moved, &JellyfinEdit{Login: nil, URL: "jf.example"},
		httpx.NewClient())
	require.ErrorIs(t, err, accounts.ErrBadURL)

	require.NoError(t, creds.Set(ctx, secrets.Item(added.ID, FieldJellyfinToken), secrets.New("revoked")))

	other := newSignInFake(t, 0)

	_, err = UpdateJellyfin(ctx, db, creds, &moved, &JellyfinEdit{Login: nil, URL: other.URL}, httpx.NewClient())
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials, "the server refuses the stored token")

	found, err := accounts.Find(ctx, db, "den")
	require.NoError(t, err)
	assert.Equal(t, server.URL, found.URL, "a refused token changes nothing")

	device, err := JellyfinDevice(&found)
	require.NoError(t, err)
	assert.Equal(t, "device-1", device, "a new sign-in keeps the stored device")

	login, err := LoginJellyfin(ctx, other.URL, device, "nick", secrets.New(signInPassword), httpx.NewClient())
	require.NoError(t, err)

	relinked, err := UpdateJellyfin(ctx, db, creds, &found, &JellyfinEdit{Login: &login, URL: ""}, nil)
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, other.URL, relinked.URL)
	assert.Equal(t, "device-1", relinked.Extra[ExtraJellyfinDevice])

	token, err := creds.Get(ctx, secrets.Item(added.ID, FieldJellyfinToken))
	require.NoError(t, err)
	assert.Equal(t, signInToken, token.Reveal())
}

// TestJellyfinDevice covers an account that records no device getting a new one.
func TestJellyfinDevice(t *testing.T) {
	t.Parallel()

	device, err := JellyfinDevice(&accounts.Account{Extra: map[string]string{}})
	require.NoError(t, err)
	assert.Contains(t, device, "gofi-")
}
