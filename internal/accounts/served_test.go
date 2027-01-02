// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// TestServerHost covers the host name a server's address shows as:
//   - never its scheme, user, password, port, path, query, or fragment, where a token can hide.
//   - the brackets of an IPv6 address dropped.
//   - nothing for an address that has no host or does not parse.
func TestServerHost(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"https://music.home.lan":                                  "music.home.lan",
		"https://nick:hunter2@music.home.lan:4533/rest?t=abc&s=1": "music.home.lan",
		"http://jellyfin.home.lan/web/#/home?api_key=secret":      "jellyfin.home.lan",
		"http://[fd00::12]:32400":                                 "fd00::12",
		"https://Plex.Example":                                    "Plex.Example",
		"music.home.lan":                                          "",
		"":                                                        "",
		"http://bad host:x":                                       "",
	}

	for address, want := range tests {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, serverHost(address))
		})
	}
}

// TestServe covers a connected server and one that could not be connected.
//
// The first browses through a cache in front of it, while searches and covers go to it directly.
// The second fails every call with its connect error and fetches no covers.
//
// Only the connected server counts plays. Both are in search as their account says, offer every
// server's album orders and the playlist orders their kind declares, and give the host of their
// address.
//
// A source named after its kind shows the label its kind declares.
func TestServe(t *testing.T) {
	t.Parallel()

	t.Run("connected", func(t *testing.T) {
		t.Parallel()

		acct := Account{
			ID: 3, Revision: 2, Name: "subsonic", Kind: KindSubsonic, URL: "https://music.home.lan:4533/navidrome",
			InSearch: true,
		}
		server := sourcemocks.NewMockServer(t)
		server.EXPECT().Source().Return(sourcemocks.NewMockSeekable(t)).Once()

		genres := func(context.Context) ([]string, error) { return []string{"Jazz"}, nil }
		server.EXPECT().Shelves().Return(source.Shelves{Genres: genres, Decades: nil}).Once()
		server.EXPECT().Orders().Return(source.Orders{
			Reversible: []catalog.AlbumSort{catalog.SortYear}, Tracks: []catalog.TrackSort{catalog.TrackTitle},
		}).Once()

		stars := sourcemocks.NewMockStarrer(t)
		server.EXPECT().Stars().Return(stars).Once()

		lists := []catalog.PlaylistSort{catalog.PlaylistAdded, catalog.PlaylistName}
		src := Served(&acct, "Subsonic", lists, server, nil)

		require.NoError(t, src.Err)
		assert.Equal(t, "Subsonic", src.Name)
		assert.Equal(t, int64(2), src.Revision)
		assert.Equal(t, "music.home.lan", src.Host)
		assert.Equal(t, source.StatusUnchecked, src.Status)
		assert.True(t, src.InSearch)
		assert.Equal(t, []catalog.AlbumSort{catalog.SortYear}, src.Reversible, "the server's reversible orders")
		assert.Equal(t, []catalog.TrackSort{catalog.TrackTitle}, src.TrackSorts, "the server's track orders")
		assert.Equal(t, catalog.Paging{Rows: 500, Local: false}, src.Paging, "a server's listings load in pages of 500")
		query := catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: catalog.SortAdded}
		server.EXPECT().Albums(mock.Anything, query).Return(catalog.Page[catalog.Album]{}, nil).Once()

		for range 2 {
			_, err := src.Browser.Albums(t.Context(), query)
			require.NoError(t, err)
		}

		require.NotNil(t, src.Refresh, "a cache in front of the server's browser answers again")

		server.EXPECT().Forget().Return().Once()
		server.EXPECT().Albums(mock.Anything, query).Return(catalog.Page[catalog.Album]{}, nil).Once()
		src.Refresh()

		_, err := src.Browser.Albums(t.Context(), query)
		require.NoError(t, err, "a refresh asks the server again, and the server forgets its lookups")

		require.NotNil(t, src.Genres, "the server lists its genres")
		assert.Nil(t, src.Decades, "and not its decades")

		found := catalog.Results{Tracks: []catalog.Track{{Source: "subsonic:3", Ref: "s1", Title: "Teardrop"}}}
		server.EXPECT().Search(mock.Anything, "tear", catalog.KindTracks, 5).Return(found, nil).Twice()

		for range 2 {
			results, searchErr := src.Searcher.Search(t.Context(), "tear", catalog.KindTracks, 5)
			require.NoError(t, searchErr)
			assert.Equal(t, found, results, "the server answers each search itself")
		}

		assert.Same(t, stars, src.Stars, "the server keeps its user's favorites")
		assert.Same(t, server, src.Art, "the server fetches its covers, past the cache")
		assert.Same(t, server, src.Report, "the server hears of its plays")

		server.EXPECT().Marker(mock.Anything).Return("scan-1", nil).Twice()

		for range 2 {
			marker, markerErr := src.Mirror.Marker(t.Context())
			require.NoError(t, markerErr)
			assert.Equal(t, "scan-1", marker, "the server answers a copy of its listings itself, past the cache")
		}

		server.EXPECT().RenamePlaylist(mock.Anything, "pl-1", "Day").Return(nil).Once()
		require.NotNil(t, src.Editor, "the server changes its playlists")
		require.NoError(t, src.Editor.RenamePlaylist(t.Context(), "pl-1", "Day"))

		track := &catalog.Track{Source: "subsonic:3", Ref: "s1", Title: "Teardrop"}
		server.EXPECT().PlayCount(mock.Anything, track).Return(catalog.PlayCount{Count: 4}, nil).Once()
		require.NotNil(t, src.PlayCount, "the server counts its plays")

		count, err := src.PlayCount(t.Context(), track)
		require.NoError(t, err)
		assert.Equal(t, catalog.PlayCount{Count: 4}, count)

		words := catalog.Lyrics{Lines: []catalog.LyricLine{{Text: "Love, love is a verb", Start: 0}}, Synced: false}
		server.EXPECT().Lyrics(mock.Anything, track).Return(words, nil).Once()
		require.NotNil(t, src.Lyrics, "the server keeps lyrics")

		lyrics, err := src.Lyrics(t.Context(), track)
		require.NoError(t, err)
		assert.Equal(t, words, lyrics)
		assert.Equal(t, catalog.AlbumSorts(), src.Sorts)
		assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistAdded, catalog.PlaylistName}, src.PlaylistSorts)

		lists[0] = catalog.PlaylistTracks
		assert.Equal(t, catalog.PlaylistAdded, src.PlaylistSorts[0], "the source keeps its own copy")
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()

		refused := fmt.Errorf("log in: %w: %w", source.ErrSignIn, errRefused)
		acct := Account{ID: 3, Name: "parlor", Kind: KindSubsonic, URL: "http://192.168.1.10:4533", InSearch: false}
		src := Served(&acct, "Subsonic", []catalog.PlaylistSort{catalog.PlaylistName}, nil, refused)

		require.ErrorIs(t, src.Err, refused)
		assert.Equal(t, "192.168.1.10", src.Host)
		assert.Equal(t, source.StatusSignIn, src.Status)
		assert.False(t, src.InSearch)
		assert.Nil(t, src.Art, "a server that could not be connected draws the art placeholder")
		assert.Nil(t, src.Stars, "nor keeps favorites")
		assert.Nil(t, src.Open, "it registers no player")
		assert.Nil(t, src.PlayCount, "it asks for no play counts")
		assert.Nil(t, src.Lyrics, "it asks for no lyrics")
		assert.Nil(t, src.Editor, "it changes no playlists")
		assert.Nil(t, src.Mirror, "it names no server to copy")
		require.ErrorContains(t, src.Err, "connect parlor")
		assert.Equal(t, catalog.AlbumSorts(), src.Sorts)
		assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistName}, src.PlaylistSorts)

		page, err := src.Browser.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
		require.ErrorIs(t, err, refused)
		assert.Empty(t, page.Items)

		tracks, err := src.Browser.AlbumTracks(t.Context(), "al-1")
		require.ErrorIs(t, err, refused)
		assert.Empty(t, tracks)

		require.NotNil(t, src.Artists, "its Artists tab lists the reason")
		artists, err := src.Artists.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 10})
		require.ErrorIs(t, err, refused)
		assert.Empty(t, artists.Items)

		require.NotNil(t, src.Tracks, "its Tracks tab lists the reason")
		all, err := src.Tracks.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 10})
		require.ErrorIs(t, err, refused)
		assert.Empty(t, all.Items)

		results, err := src.Searcher.Search(t.Context(), "mezzanine", catalog.KindAll, 5)
		require.ErrorIs(t, err, refused)
		assert.Equal(t, catalog.Results{}, results)
	})
}
