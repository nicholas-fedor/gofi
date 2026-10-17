// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestConnect covers building a server from stored credentials, which sends no request, then
// checking it, and the ways it fails: a key the server refuses, credentials missing from the
// store, an unknown kind, a bad address, an account without credential fields, and a server
// that went away.
func TestConnect(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	_, creds, acct := fixture(t, server.URL)
	ctx := t.Context()

	connected, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	software, err := connected.Describe(ctx)
	require.NoError(t, err)
	assert.Equal(t, "navidrome", software)

	require.NoError(t, creds.Set(ctx, secrets.Item(acct.ID, "apikey"), secrets.New("wrong")))

	refused, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	_, err = refused.Describe(ctx)
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)

	require.NoError(t, creds.Delete(ctx, secrets.Item(acct.ID, "apikey")))

	_, err = Connect(ctx, creds, &acct, httpx.NewClient())
	require.ErrorIs(t, err, secrets.ErrNotFound)

	other := acct
	other.Kind = "jukebox"

	_, err = Connect(ctx, creds, &other, httpx.NewClient())
	require.ErrorIs(t, err, ErrUnknownKind)

	require.NoError(t, creds.Set(ctx, secrets.Item(acct.ID, "apikey"), secrets.New(testKey)))

	bad := acct
	bad.URL = "music.example"

	_, err = Connect(ctx, creds, &bad, httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadURL)

	keyless := acct
	keyless.Fields = []string{}

	_, err = Connect(ctx, creds, &keyless, httpx.NewClient())
	require.Error(t, err, "no credential fields")

	server.Close()

	_, err = connected.Describe(ctx)
	require.Error(t, err)
}

// TestRegister covers every server account coming back in name order with its server or the
// reason it has none, a YouTube account left out, only the servers that connect registering
// their playback sources under their keys, no server being contacted, and a database that
// cannot list the accounts.
func TestRegister(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	ctx := t.Context()

	add := func(acct *accounts.Account, fields map[string]secrets.Secret) accounts.Account {
		added, addErr := accounts.Add(ctx, db, creds, acct, fields)
		require.NoError(t, addErr)

		return added
	}

	home := add(&accounts.Account{Kind: accounts.KindSubsonic, Name: "home", URL: "http://music.invalid", Server: "navidrome"},
		map[string]secrets.Secret{"apikey": secrets.New(testKey)})
	add(&accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: "http://jellyfin.invalid",
		Extra: map[string]string{ExtraJellyfinDevice: "device-1"},
	}, map[string]secrets.Secret{FieldJellyfinToken: secrets.New("tok")})
	attic := add(&accounts.Account{
		Kind: accounts.KindPlex, Name: "attic", URL: "http://plex.invalid:32400", Server: accounts.KindPlex,
		Extra: map[string]string{ExtraPlexClient: "client-1", ExtraPlexMachine: "machine-1"},
	}, map[string]secrets.Secret{FieldPlexToken: secrets.New("t"), FieldPlexAccount: secrets.New("a")})
	// A YouTube or SoundCloud account is no server, so it is left out.
	add(&accounts.Account{Kind: accounts.KindYouTube, Name: "youtube", URL: "https://www.youtube.com"}, nil)
	add(&accounts.Account{Kind: accounts.KindSoundCloud, Name: "soundcloud", URL: "https://soundcloud.com"},
		map[string]secrets.Secret{"refresh-token": secrets.New("r")})

	client, count := countingClient()
	registered := recorder{}

	conns, err := Register(ctx, db, creds, registered, client)
	require.NoError(t, err)
	require.Len(t, conns, 3)

	assert.Equal(t, []string{"attic", "den", "home"}, []string{conns[0].Acct.Name, conns[1].Acct.Name, conns[2].Acct.Name})
	require.NoError(t, conns[0].Err)
	assert.NotNil(t, conns[0].Server)
	require.ErrorIs(t, conns[1].Err, ErrMissingDetails, "den has no user ID")
	assert.Nil(t, conns[1].Server)
	require.NoError(t, conns[2].Err)
	assert.Equal(t, home.ID, conns[2].Acct.ID)

	assert.Len(t, registered, 2)
	assert.Contains(t, registered, "plex:"+strconv.FormatInt(attic.ID, 10))
	assert.Contains(t, registered, "navidrome:"+strconv.FormatInt(home.ID, 10))
	assert.Zero(t, count.total(), "connecting sends no request")

	require.NoError(t, db.Close())

	conns, err = Register(ctx, db, creds, recorder{}, client)
	require.Error(t, err)
	assert.Nil(t, conns)
}

// TestCheckAlbumQuery covers the album pages every server refuses before sending a request: a
// page that starts before the first album or holds none, and an order outside [AlbumSorts].
// Every order of [AlbumSorts] is accepted.
func TestCheckAlbumQuery(t *testing.T) {
	t.Parallel()

	// tests lists each album page and whether it is refused.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to check.
		query sources.AlbumQuery
		// wantErr is whether the page is refused with sources.ErrBadAlbumQuery.
		wantErr bool
	}{
		{name: "first page", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1}},
		{name: "later page of an artist", query: sources.AlbumQuery{Artist: "ar1", Offset: 200, Limit: 100}},
		{name: "negative offset", query: sources.AlbumQuery{Artist: "", Offset: -1, Limit: 1}, wantErr: true},
		{name: "no limit", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 0}, wantErr: true},
		{name: "negative limit", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: -5}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := checkAlbumQuery(tt.query)
			if tt.wantErr {
				require.ErrorIs(t, err, sources.ErrBadAlbumQuery)

				return
			}

			require.NoError(t, err)
		})
	}

	for _, sort := range AlbumSorts() {
		require.NoError(t, checkAlbumQuery(sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sort}), sort.String())
	}

	err := checkAlbumQuery(sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sources.AlbumSort(99)})
	require.ErrorIs(t, err, sources.ErrUnsupportedSort)
	assert.ErrorContains(t, err, "AlbumSort(99)")
}

// TestWindow covers cutting one page out of a whole listing, including pages that run past its
// end and a limit too large to add to the offset.
func TestWindow(t *testing.T) {
	t.Parallel()

	items := []int{1, 2, 3, 4, 5}

	// tests lists each page cut out of the five items.
	tests := []struct {
		// name names the case.
		name string
		// want are the items on the page.
		want []int
		// offset is how many items come before the page.
		offset int
		// limit is the most items the page holds.
		limit int
	}{
		{name: "first page", offset: 0, limit: 2, want: []int{1, 2}},
		{name: "middle page", offset: 2, limit: 2, want: []int{3, 4}},
		{name: "short last page", offset: 3, limit: 5, want: []int{4, 5}},
		{name: "at the end", offset: 5, limit: 1, want: []int{}},
		{name: "past the end", offset: 9, limit: 1, want: []int{}},
		{name: "no bound", offset: 1, limit: math.MaxInt, want: []int{2, 3, 4, 5}},
		{name: "full page", offset: 0, limit: 0, want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, window(items, tt.offset, tt.limit))
		})
	}
}

// TestConverters covers each keeping every item in order and playable leaving out the tracks
// its converter rejects.
func TestConverters(t *testing.T) {
	t.Parallel()

	double := func(n *int) int { return *n * 2 }
	assert.Equal(t, []int{2, 4, 6}, each([]int{1, 2, 3}, double))
	assert.Empty(t, each([]int(nil), double))

	odd := func(n *int) (sources.Track, bool) {
		return sources.Track{Source: "", Ref: strconv.Itoa(*n), Title: "", Artist: "", Album: "", Year: 0, Duration: 0},
			*n%2 == 1
	}

	tracks := playable([]int{1, 2, 3}, odd)
	require.Len(t, tracks, 2)
	assert.Equal(t, "1", tracks[0].Ref)
	assert.Equal(t, "3", tracks[1].Ref)
	assert.Empty(t, playable([]int(nil), odd))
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

// TestConnectListings covers the server Connect returns for each kind offering both listings, every listed artist and track carrying the account's key, and a Subsonic
// server without the OpenSubsonic extensions failing its track listing with sources.ErrNoTrackListing,
// which signing in again does not fix.
func TestConnectListings(t *testing.T) {
	t.Parallel()

	// tests lists a connected account of each kind.
	tests := []struct {
		// connect adds the account for a fake server.
		connect func(t *testing.T) (secrets.Store, accounts.Account)
		// wantErr is the error the track listing should fail with, or nil.
		wantErr error
		// name names the case.
		name string
	}{
		{
			name: "OpenSubsonic",
			connect: func(t *testing.T) (secrets.Store, accounts.Account) {
				t.Helper()

				_, creds, acct := fixture(t, subsonicFake(t, subsonicCatalog{albums: 3, total: true, openSubsonic: true}))

				return creds, acct
			},
		},
		{
			name: "plain Subsonic", wantErr: sources.ErrNoTrackListing,
			connect: func(t *testing.T) (secrets.Store, accounts.Account) {
				t.Helper()

				_, creds, acct := fixture(t, subsonicFake(t, subsonicCatalog{albums: 3, total: true, openSubsonic: false}))

				return creds, acct
			},
		},
		{
			name: "Jellyfin",
			connect: func(t *testing.T) (secrets.Store, accounts.Account) {
				t.Helper()

				fake := httptest.NewServer(http.HandlerFunc(jellyfinCatalog{albums: 3}.serve))
				t.Cleanup(fake.Close)

				_, creds, acct := jellyfinFixture(t, fake.URL, jellyfinToken)

				return creds, acct
			},
		},
		{
			name: "Plex",
			connect: func(t *testing.T) (secrets.Store, accounts.Account) {
				t.Helper()

				_, creds, acct := plexFixture(t, plextest.New(t, 0, [2]int{2, 1}))

				return creds, acct
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			creds, acct := tt.connect(t)

			server, err := Connect(t.Context(), creds, &acct, httpx.NewClient())
			require.NoError(t, err)

			query := sources.ListQuery{Offset: 0, Limit: 10}

			artists, err := listArtists(t.Context(), server, query)
			require.NoError(t, err)
			require.NotEmpty(t, artists.Items)

			for _, artist := range artists.Items {
				assert.Equal(t, acct.Key(), artist.Source)
			}

			tracks, err := listTracks(t.Context(), server, query)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.NotErrorIs(t, err, sources.ErrSignIn, "signing in again does not fix it")

				return
			}

			require.NoError(t, err)
			require.NotEmpty(t, tracks.Items)

			for _, track := range tracks.Items {
				assert.Equal(t, acct.Key(), track.Source)
			}
		})
	}
}
