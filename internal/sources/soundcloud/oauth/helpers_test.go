// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// refreshItem is the item the tests keep the refresh token in.
const refreshItem = "source/7/refresh-token"

// testRedirect is the redirect address the tests sign in with.
const testRedirect = "http://127.0.0.1:8765/callback"

// memoryKeeper keeps a session's refresh token in an in-memory secrets store.
type memoryKeeper struct {
	// creds is the store.
	creds *secretstest.Memory
}

// Keep stores the refresh token.
func (k memoryKeeper) Keep(ctx context.Context, refresh secrets.Secret) error {
	return k.creds.Set(ctx, refreshItem, refresh)
}

// Stored returns the refresh token stored.
func (k memoryKeeper) Stored(ctx context.Context) (secrets.Secret, error) {
	return k.creds.Get(ctx, refreshItem)
}

// fakeClient returns a client of the fake's app, with SoundCloud's addresses the fake answers.
//
// Parameters:
//   - fake: the fake SoundCloud.
//   - client: the HTTP client, such as the fake's.
//
// Returns:
//   - *Client: the client.
func fakeClient(fake *soundcloudtest.Fake, client *http.Client) *Client {
	endpoints := Endpoints{Authorize: fake.AuthorizeURL(), Token: fake.TokenURL()}

	return NewClient(client, endpoints, secrets.New(soundcloudtest.ClientID),
		secrets.New(soundcloudtest.ClientSecret), testRedirect)
}

// signedInSession returns a session of the fake's account, with the refresh token the fake
// issued kept in a fresh store.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - client: the HTTP client.
//
// Returns:
//   - *Session: the session, with no access token yet.
//   - *secretstest.Memory: the store.
func signedInSession(t *testing.T, fake *soundcloudtest.Fake, client *http.Client) (*Session, *secretstest.Memory) {
	t.Helper()

	creds := secretstest.NewMemory()
	refresh := secrets.New(fake.Issue())

	require.NoError(t, creds.Set(t.Context(), refreshItem, refresh))

	session := fakeClient(fake, client).Session(memoryKeeper{creds: creds}, Token{Refresh: refresh})

	return session, creds
}

// stored returns the refresh token a store holds.
//
// Parameters:
//   - t: the test.
//   - creds: the store.
//
// Returns:
//   - string: the token.
func stored(t *testing.T, creds *secretstest.Memory) string {
	t.Helper()

	value, err := creds.Get(t.Context(), refreshItem)
	require.NoError(t, err)

	return value.Reveal()
}
