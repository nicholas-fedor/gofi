// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// fixture adds a Plex source for the fake, as gofi source add plex would after sign-in.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Plex.
//
// Returns:
//   - *store.Store: the database.
//   - *secretstest.Memory: the secrets store.
//   - accounts.Account: the source.
func fixture(t *testing.T, fake *plextest.Fake) (*store.Store, *secretstest.Memory, accounts.Account) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	acct := accounts.Account{
		Kind: accounts.KindPlex, Name: "den", URL: fake.URL(), Server: accounts.KindPlex,
		Extra: map[string]string{tv.ExtraClient: "client-1", tv.ExtraMachine: plextest.Machine, tv.ExtraTV: fake.URL()},
	}

	added := accountstest.Add(t, db, creds, &acct, map[string]secrets.Secret{
		tv.FieldToken: secrets.New(fake.ServerToken()), tv.FieldAccount: secrets.New("account-token-1"),
	})

	return db, creds, added
}

// serverCalls returns one of each call that browses or searches a Plex server, so token tests can
// show that every kind renews the token the same way. The calls expect a server with at least
// one album in its first music library.
//
// Parameters:
//   - ctx: bounds the calls.
//   - server: the server.
//
// Returns:
//   - map[string]func() error: the calls by name.
func serverCalls(ctx context.Context, server source.Server) map[string]func() error {
	return map[string]func() error{
		"albums": func() error {
			_, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2})

			return err
		},
		"artist's albums": func() error {
			_, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "310", Offset: 0, Limit: 2})

			return err
		},
		"album tracks": func() error {
			_, err := server.AlbumTracks(ctx, "320")

			return err
		},
		"search": func() error {
			_, err := server.Search(ctx, "3-0", catalog.KindAll, 5)

			return err
		},
		"artists": func() error {
			_, err := listArtists(ctx, server, catalog.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"tracks": func() error {
			_, err := listTracks(ctx, server, catalog.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"playlists": func() error {
			_, err := listPlaylists(ctx, server, catalog.PlaylistQuery{Offset: 0, Limit: 2, Sort: catalog.PlaylistName})

			return err
		},
		"playlist tracks": func() error {
			_, err := playlistTracks(ctx, server, "93")

			return err
		},
	}
}

// TestServerTransientEndsWithRestart covers a server restart ending the transient token, which
// trades the stored token again without renewing through plex.tv.
func TestServerTransientEndsWithRestart(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	_, creds, acct := fixture(t, fake)
	ctx := t.Context()

	server, err := connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	_, err = server.Describe(ctx)
	require.NoError(t, err)

	fake.Restart()

	page, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2})
	require.NoError(t, err)
	assert.Len(t, page.Items, 2)
	assert.Zero(t, fake.Lookups(), "a new transient token needs no trip to plex.tv")
	assert.Equal(t, 2, fake.StoredUses(), "one trade before the restart and one after")
}

// TestServerWithoutTransientTokens covers a server that refuses to issue transient tokens:
// browsing and searching use the stored token and ask for a transient one only once.
func TestServerWithoutTransientTokens(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{3, 2})
	fake.RefuseTransient()

	_, creds, acct := fixture(t, fake)
	ctx := t.Context()

	server, err := connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	for name, call := range serverCalls(ctx, server) {
		require.NoError(t, call(), name)
	}

	page, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 2, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, []string{"322", "420"}, refs(page.Items))
	assert.Equal(t, 1, fake.TradeAttempts(), "a refusal is not asked again")
	assert.Zero(t, fake.Lookups())
}

// TestServerRenewsServerTokenOnce covers the server refusing the stored token while many calls
// run at once. They are album pages, an artist's albums, an album's tracks, a search and the
// artist and track listings. gofi looks the server's current token up on plex.tv once for them
// all and keeps it. Every call carries on.
func TestServerRenewsServerTokenOnce(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{3, 2})
	fake.RefuseTransient()

	_, creds, acct := fixture(t, fake)
	ctx := t.Context()

	server, err := connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	fake.Expire()

	calls := make([]func() error, 0, 10)
	for offset := range 4 {
		calls = append(calls, func() error {
			_, pageErr := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: offset, Limit: 2})

			return pageErr
		})
	}

	for _, call := range serverCalls(ctx, server) {
		calls = append(calls, call)
	}

	var wg sync.WaitGroup

	start := make(chan struct{})
	failures := make([]error, len(calls))

	for i, call := range calls {
		wg.Go(func() {
			<-start

			failures[i] = call()
		})
	}

	close(start)
	wg.Wait()

	for i, failure := range failures {
		require.NoError(t, failure, "call %d", i)
	}

	assert.Equal(t, 1, fake.Lookups(), "calls that all see the expired token look the new one up once")

	token, err := creds.Get(ctx, secrets.Item(acct.ID, tv.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal(), "the new server token is kept")
}

// TestServerRevokedSignIn covers gofi's sign-in being revoked: browsing and searching fail and say
// to sign in again.
func TestServerRevokedSignIn(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"albums", "artist's albums", "album tracks", "search", "artists", "tracks"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := plextest.New(t, 0, [2]int{2, 0})
			fake.RefuseTransient()

			_, creds, acct := fixture(t, fake)

			server, err := connect(t.Context(), creds, &acct, httpx.NewClient())
			require.NoError(t, err)

			fake.Expire()
			fake.Revoke()

			call := serverCalls(t.Context(), server)[name]
			for range 3 {
				require.ErrorIs(t, call(), tv.ErrSignedOut)
			}

			assert.Equal(t, 1, fake.Lookups(), "a revoked sign-in is not looked up again")
		})
	}
}

// TestServerRenewsAfterTransientRefusal covers a server that refuses transient tokens and later
// rotates its token: gofi still looks the new token up on plex.tv and carries on.
func TestServerRenewsAfterTransientRefusal(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.RefuseTransient()

	_, creds, acct := fixture(t, fake)
	ctx := t.Context()

	server, err := connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	albums := serverCalls(ctx, server)["albums"]
	require.NoError(t, albums(), "the first call learns that the server issues no transient tokens")

	fake.Expire()

	require.NoError(t, albums())
	assert.Equal(t, 1, fake.Lookups())
}

// TestServerTokenWaitHonorsContext covers a call waiting for another call's token renewal: it gives
// up when its own context ends instead of waiting for the renewal.
func TestServerTokenWaitHonorsContext(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{1, 0})
	server.tokens <- struct{}{}

	t.Cleanup(func() { <-server.tokens })

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	for name, call := range map[string]func() error{
		"current": func() error {
			_, err := server.Current(ctx)

			return err
		},
		"refresh": func() error {
			_, err := server.Refresh(ctx)

			return err
		},
	} {
		require.ErrorIs(t, call(), context.Canceled, name)
	}
}

// offline is a transport that counts the requests it is handed and fails each one without
// touching the network.
type offline struct {
	// sent counts the requests.
	sent atomic.Int32
}

// RoundTrip counts the request and fails it.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: always nil.
//   - error: always a failure.
func (o *offline) RoundTrip(req *http.Request) (*http.Response, error) {
	o.sent.Add(1)

	return nil, fmt.Errorf("%s: no network in tests", req.URL.Host)
}

// TestServerRefusesPublicHTTP covers a Plex source kept at plain http on a public address, which
// fails closed. Every call reports [pms.ErrInsecure] and no request leaves gofi, which means the
// token never crosses the internet unencrypted. The failure matches a sign-in failure, since a
// new sign-in finds the server an address the token may be sent to.
func TestServerRefusesPublicHTTP(t *testing.T) {
	t.Parallel()

	transport := &offline{sent: atomic.Int32{}}
	client := &http.Client{Transport: transport, CheckRedirect: nil, Jar: nil, Timeout: 0}
	acct := accounts.Account{
		Kind: accounts.KindPlex, Name: "den", URL: "http://203.0.113.7:32400", Server: accounts.KindPlex, ID: 2,
		Extra: map[string]string{tv.ExtraClient: "client-1", tv.ExtraMachine: plextest.Machine},
	}
	fields := map[string]secrets.Secret{
		tv.FieldToken: secrets.New("server-token-1"), tv.FieldAccount: secrets.New("account-token-1"),
	}

	server, err := newServer(&acct, fields, secretstest.NewMemory(), client)
	require.NoError(t, err)

	_, err = server.Describe(t.Context())
	require.ErrorIs(t, err, pms.ErrInsecure)
	require.ErrorIs(t, err, source.ErrSignIn, "a new sign-in fixes it")

	for name, call := range serverCalls(t.Context(), server) {
		require.ErrorIs(t, call(), pms.ErrInsecure, name)
	}

	assert.Zero(t, transport.sent.Load(), "no request left gofi")
}

// TestServerSignIn covers which failures of a connected server's calls, playback included,
// match source.ErrSignIn. These do:
//   - Refused credentials, whether a server says so with HTTP 401 or with a Subsonic error code.
//   - A revoked Plex sign-in.
//   - A Plex token that renewing cannot fix.
//
// These do not:
//   - A server error.
//   - An unreachable server.
//   - A Plex server that refuses transient tokens and then the request itself.
//
// Every failure still wraps the original error.
func TestServerSignIn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// connect connects to a server in the state the case covers.
		connect func(t *testing.T) (secrets.Store, accounts.Account, *http.Client)
		// want is the original failure every call wraps.
		want error
		// name names the case.
		name string
		// signIn reports whether the failures match source.ErrSignIn.
		signIn bool
	}{
		{
			name: "Plex revoked sign-in", want: tv.ErrSignedOut, signIn: true,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				fake := plextest.New(t, 0, [2]int{2, 0})
				_, creds, acct := fixture(t, fake)

				fake.Expire()
				fake.Revoke()

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex token renewing cannot fix", want: pms.ErrExpired, signIn: true,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				// plex.tv hands out the server's token, which the server refuses all the same.
				_, creds, acct := fixture(t, plextest.New(t, 0, [2]int{2, 0}))
				acct.URL = statusServer(t, http.StatusUnauthorized)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex transient token and request refused", want: pms.ErrForbidden, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := fixture(t, plextest.New(t, 0, [2]int{2, 0}))
				acct.URL = statusServer(t, http.StatusForbidden)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex server error", want: pms.ErrBadResponse, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := fixture(t, plextest.New(t, 0, [2]int{2, 0}))
				acct.URL = statusServer(t, http.StatusInternalServerError)

				return creds, acct, httpx.NewClient()
			},
		},
		{
			name: "Plex unreachable", want: errUnreachable, signIn: false,
			connect: func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
				t.Helper()

				_, creds, acct := fixture(t, plextest.New(t, 0, [2]int{2, 0}))

				return creds, acct, unreachableClient()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			creds, acct, client := tt.connect(t)

			server, err := connect(t.Context(), creds, &acct, client)
			require.NoError(t, err)

			for name, call := range serverCalls(t.Context(), server) {
				err := call()

				require.ErrorIs(t, err, tt.want, name)
				assert.Equal(t, tt.signIn, errors.Is(err, source.ErrSignIn), name)
			}
		})
	}
}

// TestServerMarker covers what the server says of its music libraries: each library's key with its
// change value and the time of its last scan, asked of the server each time. A change on the
// server changes it, and a library the server scans has no marker.
func TestServerMarker(t *testing.T) {
	t.Parallel()

	server, count, fake := countedServer(t, [2]int{2, 1})
	ctx := t.Context()

	marker, err := server.Marker(ctx)
	require.NoError(t, err)
	assert.Equal(t, "3:4120:4121,4:4120:4121", marker)

	again, err := server.Marker(ctx)
	require.NoError(t, err)
	assert.Equal(t, marker, again)
	assert.Equal(t, 2, count.calls(plexSections), "each marker asks the server")

	fake.Change()

	changed, err := server.Marker(ctx)
	require.NoError(t, err)
	assert.Equal(t, "3:4121:4122,4:4121:4122", changed)

	fake.Scan(true)

	_, err = server.Marker(ctx)
	require.ErrorIs(t, err, source.ErrLibraryBusy)
}

// TestServerStars covers a Plex server, which keeps no favorites of its user, so gofi keeps the
// favorites of its items alone.
func TestServerStars(t *testing.T) {
	t.Parallel()

	assert.Nil(t, (&server{}).Stars())
}
