// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// roundTrip sends a request, as an [http.RoundTripper] does.
type roundTrip func(req *http.Request) (*http.Response, error)

// RoundTrip sends the request.
func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestSessionRotates covers a renewal: it spends the stored refresh token, the store keeps the
// one that replaced it at once, the access token is reused until it is about to expire, and the
// next renewal spends the new refresh token, which the fake accepts once alone.
func TestSessionRotates(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{ExpiresIn: 30})
	session, creds := signedInSession(t, fake, fake.Client())
	first := stored(t, creds)

	access, err := session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(access.Reveal(), soundcloudtest.AccessPrefix))
	assert.NotEqual(t, first, stored(t, creds), "the new refresh token is kept")
	assert.Equal(t, fake.Refresh(), stored(t, creds))
	require.NoError(t, session.Unsaved())

	// An access token that lasts 30 seconds is within a minute of its expiry, so every call renews.
	again, err := session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	assert.NotEqual(t, access.Reveal(), again.Reveal())
	assert.Equal(t, 2, fake.Refreshes())
	assert.Equal(t, fake.Refresh(), stored(t, creds))

	fake.Change(func(opts *soundcloudtest.Options) { opts.ExpiresIn = 0 })

	held, err := session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)

	same, err := session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	assert.Equal(t, held.Reveal(), same.Reveal(), "a fresh access token is reused")
	assert.Equal(t, 3, fake.Refreshes())

	renewed, err := session.Access(t.Context(), same)
	require.NoError(t, err)
	assert.NotEqual(t, same.Reveal(), renewed.Reveal(), "a refused access token is renewed")
}

// TestSessionRenewsOnce covers calls that need a renewal at once: one renewal runs, and the
// others use the token it gave, so no call spends a refresh token another already spent.
func TestSessionRenewsOnce(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	session, creds := signedInSession(t, fake, fake.Client())

	var wg sync.WaitGroup

	tokens := make([]string, 8)
	errs := make([]error, len(tokens))

	for i := range tokens {
		wg.Go(func() {
			token, err := session.Access(t.Context(), secrets.Secret{})
			tokens[i], errs[i] = token.Reveal(), err
		})
	}

	wg.Wait()

	for i := range tokens {
		require.NoError(t, errs[i])
		assert.Equal(t, tokens[0], tokens[i])
	}

	assert.Equal(t, 1, fake.Refreshes())
	assert.Equal(t, fake.Refresh(), stored(t, creds))
}

// TestSessionOutlivesCancel covers a caller whose context ends the moment SoundCloud answers a
// renewal, as a skipped track's does: the renewal still finishes and the store keeps the new
// refresh token, so the one SoundCloud spent is never the one left.
func TestSessionOutlivesCancel(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	base := fake.Client()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		resp, err := base.Transport.RoundTrip(req)
		if strings.HasSuffix(req.URL.Path, "/oauth/token") {
			cancel()
		}

		if err != nil {
			return nil, err
		}

		return resp, nil
	})}

	session, creds := signedInSession(t, fake, client)

	_, err := session.Access(ctx, secrets.Secret{})
	require.NoError(t, err)
	assert.Equal(t, fake.Refresh(), stored(t, creds), "the renewal was kept after the caller left")
}

// TestSessionStoreDown covers a store that cannot take the renewed refresh token, as a locked
// keyring cannot: the session keeps the new token in memory and works on, the spent one is
// never sent again, Unsaved says why, and once the store is back the next call writes the token
// the session holds.
func TestSessionStoreDown(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{ExpiresIn: 30})
	session, creds := signedInSession(t, fake, fake.Client())
	spent := stored(t, creds)

	creds.SetDown(true)

	_, err := session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	require.Error(t, session.Unsaved())

	_, err = session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err, "the second renewal spends the token held in memory")
	assert.Equal(t, 2, fake.Refreshes())

	creds.SetDown(false)
	assert.Equal(t, spent, stored(t, creds), "the store missed both renewals")

	fake.Change(func(opts *soundcloudtest.Options) { opts.ExpiresIn = 0 })

	_, err = session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	require.NoError(t, session.Unsaved())
	assert.Equal(t, fake.Refresh(), stored(t, creds), "the store caught up")
}

// TestSessionCrashBeforeWrite covers the moment gofi cannot cover, a crash between SoundCloud's
// answer and the write: the store keeps the spent token, a session built from it is refused
// with ErrSignedOut, which signing in again fixes, and the store still holds the token, so the
// account and its app stay.
func TestSessionCrashBeforeWrite(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	session, creds := signedInSession(t, fake, fake.Client())
	spent := stored(t, creds)

	// The crashed process's renewal: SoundCloud answers, and nothing is written.
	_, err := fakeClient(fake, fake.Client()).Refresh(t.Context(), secrets.New(spent))
	require.NoError(t, err)

	_, err = session.Access(t.Context(), secrets.Secret{})
	require.ErrorIs(t, err, ErrSignedOut)
	assert.Equal(t, spent, stored(t, creds))
}

// TestSessionAdoptsStored covers a refresh token another session kept in the store, as a sign-in
// again from the Sources view does: the renewal SoundCloud refuses tries the stored token once,
// which works, and a store that holds the same refused token leaves the session signed out.
func TestSessionAdoptsStored(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	session, creds := signedInSession(t, fake, fake.Client())

	require.NoError(t, creds.Set(t.Context(), refreshItem, secrets.New(fake.Issue())))

	access, err := session.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	assert.Equal(t, fake.Refresh(), stored(t, creds))

	fake.Change(func(opts *soundcloudtest.Options) { opts.Revoked = true })

	_, err = session.Access(t.Context(), access)
	require.ErrorIs(t, err, ErrSignedOut)
}

// TestSessionWaitEnds covers a call that waits for another's renewal while its own context ends:
// it gives up with the context's cause.
func TestSessionWaitEnds(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	session, _ := signedInSession(t, fake, fake.Client())

	session.slot <- struct{}{}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := session.Access(ctx, secrets.Secret{})
	require.ErrorIs(t, err, context.Canceled)

	<-session.slot
}
