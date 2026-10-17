// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// unreachable is an HTTP transport for a server that never answers, as when it or the network
// is down.
type unreachable struct{}

// errUnreachable is the transport failure of every request sent through [unreachable].
var errUnreachable = errors.New("no route to the server")

// RoundTrip fails the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: always nil.
//   - error: [errUnreachable].
func (unreachable) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		_ = req.Body.Close()
	}

	return nil, errUnreachable
}

// TestSignIn covers which failures signIn wraps with sources.ErrSignIn: missing and refused credentials,
// a Plex token renewing could not fix, a revoked Plex sign-in, and a Plex address the token may
// not travel to, which a new sign-in replaces. A Plex request refused for
// its token, a server that does not answer, incomplete source details and a secrets store that
// cannot be read need no new sign-in. Every failure still carries the original error and its
// text.
func TestSignIn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// err is the original failure.
		err error
		// name names the case.
		name string
		// signIn reports whether the failure needs a new sign-in.
		signIn bool
	}{
		{name: "missing secret", err: secrets.ErrNotFound, signIn: true},
		{name: "no Subsonic credentials", err: subsonic.ErrNoCredentials, signIn: true},
		{name: "refused Subsonic credentials", err: subsonic.ErrBadCredentials, signIn: true},
		{name: "Subsonic wrong password code", err: &subsonic.APIError{Code: 40, Message: "wrong"}, signIn: true},
		{name: "Subsonic token logins unsupported", err: subsonic.ErrTokenUnsupported, signIn: true},
		{name: "refused Jellyfin token", err: jellyfin.ErrBadCredentials, signIn: true},
		{name: "Plex token renewing could not fix", err: plex.ErrExpired, signIn: true},
		{name: "revoked Plex sign-in", err: ErrSignedOut, signIn: true},
		{name: "Plex address on public http", err: plex.ErrInsecure, signIn: true},
		{name: "Plex request refused for its token", err: plex.ErrForbidden, signIn: false},
		{name: "Plex server unreachable", err: plex.ErrUnreachable, signIn: false},
		{name: "Plex server error", err: plex.ErrBadResponse, signIn: false},
		{name: "Subsonic item not found", err: subsonic.ErrNotFound, signIn: false},
		{name: "incomplete source details", err: ErrMissingDetails, signIn: false},
		{name: "secrets store unavailable", err: secrets.ErrUnavailable, signIn: false},
		{name: "wrong secrets passphrase", err: secrets.ErrWrongPassphrase, signIn: false},
		{name: "canceled", err: context.Canceled, signIn: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			failure := fmt.Errorf("home: %w", tt.err)
			err := signIn(failure)

			require.ErrorIs(t, err, tt.err, "the original failure stays in the chain")
			assert.Equal(t, tt.signIn, errors.Is(err, sources.ErrSignIn))
			assert.ErrorContains(t, err, failure.Error())
		})
	}
}

// TestSignInWrapsOnce covers nil staying nil, ErrSignedOut matching sources.ErrSignIn by itself, and a
// failure that already matches sources.ErrSignIn coming back as it is instead of wrapped twice.
func TestSignInWrapsOnce(t *testing.T) {
	t.Parallel()

	require.NoError(t, signIn(nil))
	require.ErrorIs(t, ErrSignedOut, sources.ErrSignIn)

	revoked := fmt.Errorf("den: %w", ErrSignedOut)
	assert.Equal(t, revoked, signIn(revoked))

	require.EqualError(t, signIn(signIn(secrets.ErrNotFound)), "sign in again: secret not found")
}

// TestConnectSignIn covers a credential missing from the secrets store, for each kind and
// field: connecting and registering fail with a failure that matches sources.ErrSignIn and still says
// the secret was not found.
func TestConnectSignIn(t *testing.T) {
	t.Parallel()

	plexSource := func(t *testing.T) (*store.Store, *secretstest.Memory, accounts.Account) {
		t.Helper()

		return plexFixture(t, plextest.New(t, 0, [2]int{1, 0}))
	}

	tests := []struct {
		// add adds the source with every credential.
		add func(t *testing.T) (*store.Store, *secretstest.Memory, accounts.Account)
		// name names the case.
		name string
		// field is the credential field missing from the store.
		field string
	}{
		{
			name: "Subsonic API key", field: "apikey",
			add: func(t *testing.T) (*store.Store, *secretstest.Memory, accounts.Account) {
				t.Helper()

				return fixture(t, "http://music.invalid")
			},
		},
		{
			name: "Jellyfin token", field: FieldJellyfinToken,
			add: func(t *testing.T) (*store.Store, *secretstest.Memory, accounts.Account) {
				t.Helper()

				return jellyfinFixture(t, "http://jellyfin.invalid", jellyfinToken)
			},
		},
		{name: "Plex server token", field: FieldPlexToken, add: plexSource},
		{name: "Plex account token", field: FieldPlexAccount, add: plexSource},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, creds, acct := tt.add(t)
			ctx := t.Context()

			require.NoError(t, creds.Delete(ctx, secrets.Item(acct.ID, tt.field)))

			_, err := Connect(ctx, creds, &acct, httpx.NewClient())
			require.ErrorIs(t, err, sources.ErrSignIn)
			require.ErrorIs(t, err, secrets.ErrNotFound)

			conns, err := Register(ctx, db, creds, recorder{}, httpx.NewClient())
			require.NoError(t, err)
			require.Len(t, conns, 1)
			require.ErrorIs(t, conns[0].Err, sources.ErrSignIn)
			require.ErrorIs(t, conns[0].Err, secrets.ErrNotFound)
		})
	}
}

// TestServerSignIn covers which failures of a connected server's calls, playback included,
// match sources.ErrSignIn for each kind. Refused credentials, whether a server says so with HTTP 401 or
// with a Subsonic error code, a revoked Plex sign-in and a Plex token that renewing cannot fix
// do. A server error, an unreachable server, and a Plex server that
// refuses transient tokens and then the request itself do not. Every failure still carries
// the original error.
func TestServerSignIn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// connect connects to a server in the state the case covers.
		connect func(t *testing.T) (secrets.Store, accounts.Account, *http.Client)
		// want is the original failure every call carries.
		want error
		// name names the case.
		name string
		// signIn reports whether the failures match sources.ErrSignIn.
		signIn bool
	}{
		{
			name: "Subsonic refused key", want: subsonic.ErrBadCredentials, signIn: true,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := fixture(t, navidrome(t).URL)
				require.NoError(t, creds.Set(t.Context(), secrets.Item(acct.ID, "apikey"), secrets.New("wrong")))

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Subsonic HTTP 401", want: subsonic.ErrBadCredentials, signIn: true,
			connect: subsonicAnswering(http.StatusUnauthorized, ""),
		},
		{
			name: "Subsonic HTTP 401 with code 40", want: subsonic.ErrBadCredentials, signIn: true,
			connect: subsonicAnswering(http.StatusUnauthorized, subsonicError(40)),
		},
		{
			name: "Subsonic token unsupported", want: subsonic.ErrTokenUnsupported, signIn: true,
			connect: subsonicAnswering(http.StatusOK, subsonicError(41)),
		},
		{
			name: "Subsonic invalid API key", want: subsonic.ErrBadCredentials, signIn: true,
			connect: subsonicAnswering(http.StatusOK, subsonicError(44)),
		},
		{
			name: "Subsonic server error", want: subsonic.ErrBadResponse, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := fixture(t, statusServer(t, http.StatusInternalServerError))

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Subsonic unreachable", want: errUnreachable, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := fixture(t, "http://music.invalid")

				return creds, acct, unreachableClient()
			},
		},
		{
			name: "Jellyfin refused token", want: jellyfin.ErrBadCredentials, signIn: true,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				fake := httptest.NewServer(http.HandlerFunc(jellyfinCatalog{albums: 2}.serve))
				t.Cleanup(fake.Close)

				_, creds, acct := jellyfinFixture(t, fake.URL, "wrong")

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Jellyfin HTTP 401", want: jellyfin.ErrBadCredentials, signIn: true,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := jellyfinFixture(t, statusServer(t, http.StatusUnauthorized), jellyfinToken)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Jellyfin server error", want: jellyfin.ErrBadResponse, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := jellyfinFixture(t, statusServer(t, http.StatusInternalServerError), jellyfinToken)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Jellyfin unreachable", want: errUnreachable, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := jellyfinFixture(t, "http://jellyfin.invalid", jellyfinToken)

				return creds, acct, unreachableClient()
			},
		},
		{
			name: "Plex revoked sign-in", want: ErrSignedOut, signIn: true,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				fake := plextest.New(t, 0, [2]int{2, 0})
				_, creds, acct := plexFixture(t, fake)

				fake.Expire()
				fake.Revoke()

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex token renewing cannot fix", want: plex.ErrExpired, signIn: true,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				// plex.tv hands out the server's token, which the server refuses all the same.
				_, creds, acct := plexFixture(t, plextest.New(t, 0, [2]int{2, 0}))
				acct.URL = statusServer(t, http.StatusUnauthorized)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex transient token and request refused", want: plex.ErrForbidden, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := plexFixture(t, plextest.New(t, 0, [2]int{2, 0}))
				acct.URL = statusServer(t, http.StatusForbidden)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex server error", want: plex.ErrBadResponse, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := plexFixture(t, plextest.New(t, 0, [2]int{2, 0}))
				acct.URL = statusServer(t, http.StatusInternalServerError)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex unreachable", want: errUnreachable, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := plexFixture(t, plextest.New(t, 0, [2]int{2, 0}))

				return creds, acct, unreachableClient()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			creds, acct, client := tt.connect(t)

			server, err := Connect(t.Context(), creds, &acct, client)
			require.NoError(t, err)

			for name, call := range serverCalls(t.Context(), server) {
				err := call()

				require.ErrorIs(t, err, tt.want, name)
				assert.Equal(t, tt.signIn, errors.Is(err, sources.ErrSignIn), name)
			}
		})
	}
}

// plainSource is a playback source that cannot open tracks partway through.
type plainSource struct{}

// refusingSeeker is a playback source whose server refuses its token.
type refusingSeeker struct{ plainSource }

// Open fails.
func (plainSource) Open(context.Context, string) (*sources.Stream, error) { return nil, errUnreachable }

// OpenAt fails as a server that refuses the token does.
func (refusingSeeker) OpenAt(context.Context, string, time.Duration) (*sources.Stream, error) {
	return nil, jellyfin.ErrBadCredentials
}

// TestSignInSourceOpenAt covers opening partway through a source wrapped for sign-in failures: a
// refused token matches sources.ErrSignIn, and a source that cannot open partway through says so.
func TestSignInSourceOpenAt(t *testing.T) {
	t.Parallel()

	_, err := signInSource{source: refusingSeeker{}}.OpenAt(t.Context(), "song", time.Second)
	require.ErrorIs(t, err, sources.ErrSignIn)

	_, err = signInSource{source: plainSource{}}.OpenAt(t.Context(), "song", time.Second)
	require.ErrorIs(t, err, audio.ErrNotSeekable)
}
