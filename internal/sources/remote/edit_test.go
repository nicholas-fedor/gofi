// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// TestUpdateSubsonic covers editing a Subsonic source: an empty password keeps the stored token,
// which logs in at the new address before it is recorded, a new password stores a new salted
// token through the add's path, and an edit that changes nothing sends nothing.
func TestUpdateSubsonic(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	first, second := tokenServer(t, ""), tokenServer(t, "")

	added, _, err := AddSubsonic(ctx, db, creds, "Navidrome", first.URL, tokenAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)

	before := creds.Items()

	unchanged, err := UpdateSubsonic(ctx, db, creds, &added,
		&SubsonicEdit{URL: first.URL, User: tokenUser, Password: secrets.Secret{}}, nil)
	require.NoError(t, err, "an edit that changes nothing builds no client")
	assert.Equal(t, added, unchanged)

	moved, err := UpdateSubsonic(ctx, db, creds, &added,
		&SubsonicEdit{URL: " " + second.URL + " ", User: tokenUser, Password: secrets.Secret{}}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, second.URL, moved.URL)
	assert.Equal(t, added.ID, moved.ID)
	assert.Equal(t, before, creds.Items(), "an empty password keeps the token")

	found, err := accounts.Find(ctx, db, "Navidrome")
	require.NoError(t, err)
	assert.Equal(t, second.URL, found.URL)

	_, err = UpdateSubsonic(ctx, db, creds, &found,
		&SubsonicEdit{URL: second.URL, User: "someone", Password: secrets.Secret{}}, httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadCredentials, "the old token logs in as the new user")

	_, err = UpdateSubsonic(ctx, db, creds, &found,
		&SubsonicEdit{URL: second.URL, User: tokenUser, Password: secrets.New("wrong")}, httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)
	assert.Equal(t, before, creds.Items(), "a refused password stores nothing")

	relinked, err := UpdateSubsonic(ctx, db, creds, &found,
		&SubsonicEdit{URL: second.URL, User: tokenUser, Password: secrets.New(tokenPassword)}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.NotEqual(t, before, creds.Items(), "a new password stores a new salt and token")

	for item, value := range creds.Items() {
		assert.NotEqual(t, tokenPassword, value.Reveal(), "the password is not stored, %s", item)
	}
}

// TestUpdateSubsonicRefusals covers the edits refused before anything is sent: an address no
// client accepts, a password with no user, and a user for a source that logs in with an API key.
func TestUpdateSubsonicRefusals(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()

	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "keyed", URL: "https://music.example", InSearch: true}
	keyed := subsonic.APIKeyAuth(secrets.New("k3y"))

	added, err := accounts.Add(ctx, db, creds, &acct, keyed.Fields())
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		edit SubsonicEdit
		err  error
	}{
		{
			name: "bad address", edit: SubsonicEdit{URL: "music.example", User: "", Password: secrets.Secret{}},
			err: accounts.ErrBadURL,
		},
		{
			name: "password with no user", edit: SubsonicEdit{URL: acct.URL, User: "", Password: secrets.New("pw")},
			err: ErrNoSubsonicUser,
		},
		{
			name: "user for an API key", edit: SubsonicEdit{URL: acct.URL, User: "nick", Password: secrets.Secret{}},
			err: ErrKeyHasNoUser,
		},
	} {
		_, err = UpdateSubsonic(ctx, db, creds, &added, &tc.edit, httpx.NewClient())
		require.ErrorIs(t, err, tc.err, tc.name)
	}
}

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
