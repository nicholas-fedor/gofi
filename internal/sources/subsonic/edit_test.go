// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestUpdate covers editing a Subsonic source: an empty password keeps the stored token,
// which logs in at the new address before it is recorded, a new password stores a new salted
// token through the add's path, and an edit that changes nothing sends nothing.
func TestUpdate(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	first, second := tokenServer(t, ""), tokenServer(t, "")

	added, _, err := Add(ctx, db, creds, "Navidrome", first.URL, passwordAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)

	before := creds.Items()

	unchanged, err := Update(ctx, db, creds, &added,
		&Edit{URL: first.URL, User: tokenUser, Password: secrets.Secret{}}, nil)
	require.NoError(t, err, "an edit that changes nothing builds no client")
	assert.Equal(t, added, unchanged)

	moved, err := Update(ctx, db, creds, &added,
		&Edit{URL: " " + second.URL + " ", User: tokenUser, Password: secrets.Secret{}}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, second.URL, moved.URL)
	assert.Equal(t, added.ID, moved.ID)
	assert.Equal(t, before, creds.Items(), "an empty password keeps the token")

	found, err := accounts.Find(ctx, db, "Navidrome")
	require.NoError(t, err)
	assert.Equal(t, second.URL, found.URL)

	_, err = Update(ctx, db, creds, &found,
		&Edit{URL: second.URL, User: "someone", Password: secrets.Secret{}}, httpx.NewClient())
	require.ErrorIs(t, err, ErrBadCredentials, "the old token logs in as the new user")

	_, err = Update(ctx, db, creds, &found,
		&Edit{URL: second.URL, User: tokenUser, Password: secrets.New("wrong")}, httpx.NewClient())
	require.ErrorIs(t, err, ErrBadCredentials)
	assert.Equal(t, before, creds.Items(), "a refused password stores nothing")

	relinked, err := Update(ctx, db, creds, &found,
		&Edit{URL: second.URL, User: tokenUser, Password: secrets.New(tokenPassword)}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.NotEqual(t, before, creds.Items(), "a new password stores a new salt and token")

	for item, value := range creds.Items() {
		assert.NotEqual(t, tokenPassword, value.Reveal(), "the password is not stored, %s", item)
	}
}

// TestUpdateRefusals covers the edits refused before anything is sent: an address no
// client accepts, a password with no user, and a user for a source that logs in with an API key.
func TestUpdateRefusals(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()

	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "keyed", URL: "https://music.example", InSearch: true}
	keyed := APIKeyAuth(secrets.New("k3y"))

	added, err := accounts.Add(ctx, db, creds, &acct, keyed.Fields())
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		edit Edit
		err  error
	}{
		{
			name: "bad address", edit: Edit{URL: "music.example", User: "", Password: secrets.Secret{}},
			err: accounts.ErrBadURL,
		},
		{
			name: "password with no user", edit: Edit{URL: acct.URL, User: "", Password: secrets.New("pw")},
			err: ErrNoUser,
		},
		{
			name: "user for an API key", edit: Edit{URL: acct.URL, User: "nick", Password: secrets.Secret{}},
			err: ErrKeyHasNoUser,
		},
	} {
		_, err = Update(ctx, db, creds, &added, &tc.edit, httpx.NewClient())
		require.ErrorIs(t, err, tc.err, tc.name)
	}
}
