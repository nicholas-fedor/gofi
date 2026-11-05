// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// testAccount is the account the tests' sources belong to.
func testAccount() accounts.Account {
	acct := newAccount(soundcloudkind.Name, soundcloudtest.DefaultUser, soundcloudkind.RedirectURI)
	acct.ID = 7

	return acct
}

// signedIn returns a secrets store holding the fake's app and a refresh token the fake issued,
// as a source added earlier keeps them.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//
// Returns:
//   - *secretstest.Memory: the store.
func signedIn(t *testing.T, fake *soundcloudtest.Fake) *secretstest.Memory {
	t.Helper()

	creds := secretstest.NewMemory()
	acct := testAccount()

	for field, value := range map[string]string{
		soundcloudkind.FieldClientID: soundcloudtest.ClientID, soundcloudkind.FieldClientSecret: soundcloudtest.ClientSecret,
		soundcloudkind.FieldRefreshToken: fake.Issue(),
	} {
		require.NoError(t, creds.Set(t.Context(), map[string]secrets.Secret{secrets.Item(acct.ID, field): secrets.New(value)}))
	}

	return creds
}

// connected returns the source of the tests' account on the fake, through its client.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//
// Returns:
//   - *Source: the source.
//   - *secretstest.Memory: the secrets store it keeps the refresh tokens in.
func connected(t *testing.T, fake *soundcloudtest.Fake) (*Source, *secretstest.Memory) {
	t.Helper()

	creds := signedIn(t, fake)
	acct := testAccount()

	src, err := Connect(t.Context(), creds, &acct, fake.Client(), "")
	require.NoError(t, err)

	return src, creds
}

// storedRefresh returns the refresh token the store keeps for the tests' account.
//
// Parameters:
//   - t: the test.
//   - creds: the store.
//
// Returns:
//   - string: the token.
func storedRefresh(t *testing.T, creds secrets.Store) string {
	t.Helper()

	acct := testAccount()

	value, err := creds.Get(t.Context(), secrets.Item(acct.ID, soundcloudkind.FieldRefreshToken))
	require.NoError(t, err)

	return value.Reveal()
}

// openDB opens a fresh database for the tests' accounts.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database, closed when the test ends.
func openDB(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// assertNoSecrets checks that a text holds none of the fake's secrets: the client secret, a
// token, a code, or a signed CDN address.
//
// Parameters:
//   - t: the test.
//   - text: the text, such as an error or a log.
func assertNoSecrets(t *testing.T, text string) {
	t.Helper()

	for _, secret := range []string{
		soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
		soundcloudtest.CodePrefix, soundcloudtest.Signature, "Policy=",
	} {
		assert.NotContains(t, text, secret, "%q holds %q", text, secret)
	}
}

// newAccount returns a SoundCloud account, in search, signed in as user through redirect.
//
// Parameters:
//   - name: the source name.
//   - user: the account's username.
//   - redirect: the redirect address the sign-in used.
//
// Returns:
//   - accounts.Account: the account, for [accounts.Add] to fill in.
func newAccount(name, user, redirect string) accounts.Account {
	return accounts.Account{
		Added: time.Time{}, Kind: accounts.KindSoundCloud, Name: name, URL: soundcloudkind.Home, User: user, Server: "",
		Extra: map[string]string{soundcloudkind.ExtraRedirect: redirect}, Fields: nil, ID: 0, InSearch: true,
	}
}
