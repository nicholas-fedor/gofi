// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	sourcesmocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	remotemocks "github.com/nicholas-fedor/gofi/internal/sources/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// artistServer is a server that lists its artists but not its tracks.
type artistServer struct {
	*remotemocks.MockServer
	*sourcesmocks.MockArtistBrowser
}

// trackServer is a server that lists its tracks but not its artists.
type trackServer struct {
	*remotemocks.MockServer
	*sourcesmocks.MockTrackBrowser
}

// listingServer is a server that lists both its artists and its tracks.
type listingServer struct {
	*remotemocks.MockServer
	*sourcesmocks.MockArtistBrowser
	*sourcesmocks.MockTrackBrowser
}

// TestWithSignIn covers the wrapper offering exactly the listings of the server it wraps, for
// each mix of them, passing each listing's page through, and marking a listing's failure with
// sources.ErrSignIn only when signing in again fixes it.
func TestWithSignIn(t *testing.T) {
	t.Parallel()

	// tests lists each mix of listings a server can offer.
	tests := []struct {
		// server builds the server from mocks of its parts.
		server func(*remotemocks.MockServer, *sourcesmocks.MockArtistBrowser, *sourcesmocks.MockTrackBrowser) Server
		// name names the case.
		name string
		// artists reports whether the server lists its artists.
		artists bool
		// tracks reports whether the server lists its tracks.
		tracks bool
	}{
		{
			name: "no listings",
			server: func(base *remotemocks.MockServer, _ *sourcesmocks.MockArtistBrowser,
				_ *sourcesmocks.MockTrackBrowser,
			) Server {
				return base
			},
		},
		{
			name: "artists only", artists: true,
			server: func(base *remotemocks.MockServer, artists *sourcesmocks.MockArtistBrowser,
				_ *sourcesmocks.MockTrackBrowser,
			) Server {
				return artistServer{MockServer: base, MockArtistBrowser: artists}
			},
		},
		{
			name: "tracks only", tracks: true,
			server: func(base *remotemocks.MockServer, _ *sourcesmocks.MockArtistBrowser,
				tracks *sourcesmocks.MockTrackBrowser,
			) Server {
				return trackServer{MockServer: base, MockTrackBrowser: tracks}
			},
		},
		{
			name: "artists and tracks", artists: true, tracks: true,
			server: func(base *remotemocks.MockServer, artists *sourcesmocks.MockArtistBrowser,
				tracks *sourcesmocks.MockTrackBrowser,
			) Server {
				return listingServer{MockServer: base, MockArtistBrowser: artists, MockTrackBrowser: tracks}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			artists, tracks := sourcesmocks.NewMockArtistBrowser(t), sourcesmocks.NewMockTrackBrowser(t)
			server := withSignIn(tt.server(remotemocks.NewMockServer(t), artists, tracks))

			_, listsArtists := server.(sources.ArtistBrowser)
			_, listsTracks := server.(sources.TrackBrowser)
			assert.Equal(t, tt.artists, listsArtists)
			assert.Equal(t, tt.tracks, listsTracks)

			query := sources.ListQuery{Offset: 3, Limit: 2}

			if tt.artists {
				page := sources.Page[sources.Artist]{
					Items: []sources.Artist{{Source: "navidrome:3", Ref: "ar1", Name: "Portishead", Albums: 3}}, Total: 4,
				}

				artists.EXPECT().Artists(mock.Anything, query).Return(page, nil).Once()
				artists.EXPECT().Artists(mock.Anything, query).Return(sources.Page[sources.Artist]{}, subsonic.ErrBadCredentials).Once()
				artists.EXPECT().Artists(mock.Anything, query).Return(sources.Page[sources.Artist]{}, errUnreachable).Once()

				got, err := listArtists(t.Context(), server, query)
				require.NoError(t, err)
				assert.Equal(t, page, got)

				_, err = listArtists(t.Context(), server, query)
				require.ErrorIs(t, err, sources.ErrSignIn)
				require.ErrorIs(t, err, subsonic.ErrBadCredentials)

				_, err = listArtists(t.Context(), server, query)
				require.ErrorIs(t, err, errUnreachable)
				require.NotErrorIs(t, err, sources.ErrSignIn)
			}

			if tt.tracks {
				page := sources.Page[sources.Track]{
					Items: []sources.Track{{Source: "navidrome:3", Ref: "s1", Title: "Roads"}}, Total: sources.TotalUnknown,
				}

				tracks.EXPECT().Tracks(mock.Anything, query).Return(page, nil).Once()
				tracks.EXPECT().Tracks(mock.Anything, query).Return(sources.Page[sources.Track]{}, secrets.ErrNotFound).Once()
				tracks.EXPECT().Tracks(mock.Anything, query).Return(sources.Page[sources.Track]{}, sources.ErrNoTrackListing).Once()

				got, err := listTracks(t.Context(), server, query)
				require.NoError(t, err)
				assert.Equal(t, page, got)

				_, err = listTracks(t.Context(), server, query)
				require.ErrorIs(t, err, sources.ErrSignIn)
				require.ErrorIs(t, err, secrets.ErrNotFound)

				_, err = listTracks(t.Context(), server, query)
				require.ErrorIs(t, err, sources.ErrNoTrackListing)
				require.NotErrorIs(t, err, sources.ErrSignIn)
			}
		})
	}
}

// TestConnectListings covers the server Connect returns for each kind offering both listings
// through its wrapper, every listed artist and track carrying the account's key, and a Subsonic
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

// subsonicFake starts a fake Subsonic server holding catalog, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//
// Returns:
//   - string: the server's address.
func subsonicFake(t *testing.T, catalog subsonicCatalog) string {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(catalog.serve))
	t.Cleanup(fake.Close)

	return fake.URL
}
