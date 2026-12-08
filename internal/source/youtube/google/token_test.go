// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// refreshOnly returns a token with the fake's refresh token alone, as a stored sign-in has.
//
// Returns:
//   - *oauth.Token: the token.
func refreshOnly() *oauth.Token {
	return &oauth.Token{Expires: time.Time{}, Access: secrets.Secret{}, Refresh: secrets.New(googletest.RefreshToken)}
}

// TestSessionRenews covers the access token. The first call renews it from the refresh token,
// and later calls reuse it. Calls that the API refuses together renew it once. The renewal ahead
// of the token's expiry is the work of [oauth.Session].
func TestSessionRenews(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick"})
	session := newTestClient(fake).Session(&oauth.MemoryKeeper{}, refreshOnly())
	ctx := t.Context()

	_, err := session.Channel(ctx)
	require.NoError(t, err)
	_, err = session.Channel(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, fake.Issued(), "the second call reuses the access token")

	fake.DropAccess()

	var wg sync.WaitGroup

	for range 4 {
		wg.Go(func() {
			_, callErr := session.Channel(ctx)
			assert.NoError(t, callErr)
		})
	}

	wg.Wait()
	assert.Equal(t, 2, fake.Issued(), "the refused calls renew once")
}

// TestSessionSignedOut covers a refresh token Google no longer accepts, such as one a client in
// the Testing state got seven days ago. It also covers an access token the API refuses even when
// new. Both need signing in again.
func TestSessionSignedOut(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Revoked: true})
	session := newTestClient(fake).Session(&oauth.MemoryKeeper{}, refreshOnly())

	_, err := session.Channel(t.Context())
	require.ErrorIs(t, err, ErrSignedOut)

	fake.Change(func(opts *googletest.Options) { opts.Revoked = false })

	fresh := &oauth.Token{
		Expires: time.Now().Add(time.Hour), Access: secrets.New("ya29.unknown"),
		Refresh: secrets.New(googletest.RefreshToken),
	}
	session = newTestClient(fake).Session(&oauth.MemoryKeeper{}, fresh)

	_, err = session.Channel(t.Context())
	require.NoError(t, err, "a refused access token is renewed")

	fake.Change(func(opts *googletest.Options) { opts.Revoked = true })
	fake.DropAccess()

	_, err = session.Channel(t.Context())
	require.ErrorIs(t, err, ErrSignedOut)
}

// TestRefreshKeepsToken covers a renewal that Google gives no refresh token with. The token
// returned has the refresh token the renewal used.
func TestRefreshKeepsToken(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{})

	token, err := newTestClient(fake).Refresh(t.Context(), secrets.New(googletest.RefreshToken))
	require.NoError(t, err)
	assert.Equal(t, googletest.RefreshToken, token.Refresh.Reveal())
	assert.Equal(t, googletest.AccessPrefix+"1", token.Access.Reveal())
}
