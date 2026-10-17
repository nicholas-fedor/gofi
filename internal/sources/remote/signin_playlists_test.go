// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	sourcesmocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	remotemocks "github.com/nicholas-fedor/gofi/internal/sources/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// playlistServer is a server that lists its playlists but neither its artists nor its tracks.
type playlistServer struct {
	*remotemocks.MockServer
	*sourcesmocks.MockPlaylistBrowser
}

// artistPlaylistServer is a server that lists its artists and its playlists.
type artistPlaylistServer struct {
	*remotemocks.MockServer
	*sourcesmocks.MockArtistBrowser
	*sourcesmocks.MockPlaylistBrowser
}

// trackPlaylistServer is a server that lists its tracks and its playlists.
type trackPlaylistServer struct {
	*remotemocks.MockServer
	*sourcesmocks.MockTrackBrowser
	*sourcesmocks.MockPlaylistBrowser
}

// fullServer is a server that lists its artists, its tracks and its playlists.
type fullServer struct {
	*remotemocks.MockServer
	*sourcesmocks.MockArtistBrowser
	*sourcesmocks.MockTrackBrowser
	*sourcesmocks.MockPlaylistBrowser
}

// TestWithSignInPlaylists covers the wrapper offering the playlist listing beside exactly the
// other listings of the server it wraps, passing pages and tracks through, and marking a
// playlist call's failure with sources.ErrSignIn only when signing in again fixes it.
func TestWithSignInPlaylists(t *testing.T) {
	t.Parallel()

	// tests lists each mix of listings a server that lists its playlists can offer.
	tests := []struct {
		// server builds the server from mocks of its parts.
		server func(*remotemocks.MockServer, *sourcesmocks.MockArtistBrowser, *sourcesmocks.MockTrackBrowser,
			*sourcesmocks.MockPlaylistBrowser) Server
		// name names the case.
		name string
		// artists reports whether the server lists its artists.
		artists bool
		// tracks reports whether the server lists its tracks.
		tracks bool
	}{
		{
			name: "playlists only",
			server: func(base *remotemocks.MockServer, _ *sourcesmocks.MockArtistBrowser, _ *sourcesmocks.MockTrackBrowser,
				lists *sourcesmocks.MockPlaylistBrowser,
			) Server {
				return playlistServer{MockServer: base, MockPlaylistBrowser: lists}
			},
		},
		{
			name: "artists and playlists", artists: true,
			server: func(base *remotemocks.MockServer, artists *sourcesmocks.MockArtistBrowser,
				_ *sourcesmocks.MockTrackBrowser, lists *sourcesmocks.MockPlaylistBrowser,
			) Server {
				return artistPlaylistServer{MockServer: base, MockArtistBrowser: artists, MockPlaylistBrowser: lists}
			},
		},
		{
			name: "tracks and playlists", tracks: true,
			server: func(base *remotemocks.MockServer, _ *sourcesmocks.MockArtistBrowser,
				tracks *sourcesmocks.MockTrackBrowser, lists *sourcesmocks.MockPlaylistBrowser,
			) Server {
				return trackPlaylistServer{MockServer: base, MockTrackBrowser: tracks, MockPlaylistBrowser: lists}
			},
		},
		{
			name: "every listing", artists: true, tracks: true,
			server: func(base *remotemocks.MockServer, artists *sourcesmocks.MockArtistBrowser,
				tracks *sourcesmocks.MockTrackBrowser, lists *sourcesmocks.MockPlaylistBrowser,
			) Server {
				return fullServer{
					MockServer: base, MockArtistBrowser: artists, MockTrackBrowser: tracks, MockPlaylistBrowser: lists,
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			artists, tracks := sourcesmocks.NewMockArtistBrowser(t), sourcesmocks.NewMockTrackBrowser(t)
			lists := sourcesmocks.NewMockPlaylistBrowser(t)
			server := withSignIn(tt.server(remotemocks.NewMockServer(t), artists, tracks, lists))

			_, listsArtists := server.(sources.ArtistBrowser)
			_, listsTracks := server.(sources.TrackBrowser)
			_, listsPlaylists := server.(sources.PlaylistBrowser)
			assert.Equal(t, tt.artists, listsArtists)
			assert.Equal(t, tt.tracks, listsTracks)
			assert.True(t, listsPlaylists)

			query := sources.ListQuery{Offset: 3, Limit: 2}
			page := sources.Page[sources.Playlist]{
				Items: []sources.Playlist{{Source: "navidrome:3", Ref: "pl1", Title: "Night", Count: 4}}, Total: 4,
			}

			lists.EXPECT().Playlists(mock.Anything, query).Return(page, nil).Once()
			lists.EXPECT().Playlists(mock.Anything, query).Return(sources.Page[sources.Playlist]{},
				subsonic.ErrBadCredentials).Once()
			lists.EXPECT().Playlists(mock.Anything, query).Return(sources.Page[sources.Playlist]{}, errUnreachable).Once()

			got, err := listPlaylists(t.Context(), server, query)
			require.NoError(t, err)
			assert.Equal(t, page, got)

			_, err = listPlaylists(t.Context(), server, query)
			require.ErrorIs(t, err, sources.ErrSignIn)
			require.ErrorIs(t, err, subsonic.ErrBadCredentials)

			_, err = listPlaylists(t.Context(), server, query)
			require.ErrorIs(t, err, errUnreachable)
			require.NotErrorIs(t, err, sources.ErrSignIn)

			songs := []sources.Track{{Source: "navidrome:3", Ref: "s1", Title: "Roads"}}

			lists.EXPECT().PlaylistTracks(mock.Anything, "pl1").Return(songs, nil).Once()
			lists.EXPECT().PlaylistTracks(mock.Anything, "pl1").Return(nil, secrets.ErrNotFound).Once()
			lists.EXPECT().PlaylistTracks(mock.Anything, "pl1").Return(nil, plex.ErrNotFound).Once()

			gotTracks, err := playlistTracks(t.Context(), server, "pl1")
			require.NoError(t, err)
			assert.Equal(t, songs, gotTracks)

			_, err = playlistTracks(t.Context(), server, "pl1")
			require.ErrorIs(t, err, sources.ErrSignIn)
			require.ErrorIs(t, err, secrets.ErrNotFound)

			_, err = playlistTracks(t.Context(), server, "pl1")
			require.ErrorIs(t, err, plex.ErrNotFound)
			require.NotErrorIs(t, err, sources.ErrSignIn)

			if tt.artists {
				artists.EXPECT().Artists(mock.Anything, query).Return(sources.Page[sources.Artist]{}, plex.ErrExpired).Once()

				_, err = listArtists(t.Context(), server, query)
				require.ErrorIs(t, err, sources.ErrSignIn)
			}

			if tt.tracks {
				tracks.EXPECT().Tracks(mock.Anything, query).Return(sources.Page[sources.Track]{}, plex.ErrInsecure).Once()

				_, err = listTracks(t.Context(), server, query)
				require.ErrorIs(t, err, sources.ErrSignIn)
			}
		})
	}
}
