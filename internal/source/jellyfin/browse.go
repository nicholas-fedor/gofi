// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// The Jellyfin server lists its playlists.
var _ source.PlaylistBrowser = (*server)(nil)

// Shelves returns the listings of the genres of the server's albums and of the decades they come
// from.
//
// Returns:
//   - source.Shelves: the listings.
func (s *server) Shelves() source.Shelves {
	return source.Shelves{Genres: s.genres, Decades: s.decades}
}

// Orders returns the orders the server lists in beyond the album orders every server offers, all
// through SortBy and SortOrder:
//   - every album order but the random one, the other way.
//   - artists by name or by when it added them, each either way.
//   - every track order, each either way.
//
// Returns:
//   - source.Orders: the orders.
func (s *server) Orders() source.Orders {
	return source.Orders{
		Reversible: []catalog.AlbumSort{
			catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortPlays,
		},
		Artists: []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAdded},
		Tracks:  catalog.TrackSorts(),
	}
}

// Artists returns one page of the user's album artists by name or by when the server added each,
// either way, each with its item ID as its Ref. The Ref selects the artist's albums through
// [catalog.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort] for the album count order,
//     or the call failure.
func (s *server) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckArtistQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.AlbumArtists(ctx, s.userID, &query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	return catalog.Page[catalog.Artist]{Items: catalog.Convert(items, s.artist), Total: total, Skipped: 0}, nil
}

// Tracks returns one page of the user's tracks in the query's order, either way. By artist they
// come by album artist, album, disc, and track, each with its item ID as its Ref.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the playable tracks, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckTrackQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Tracks(ctx, s.userID, &query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return catalog.PlayablePage(catalog.Page[api.Item]{Items: items, Total: total, Skipped: 0}, s.track), nil
}

// DatedTracks returns one page of the user's tracks by album artist, each with when the server
// added it and its item ID as its Ref.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: the tracks, and how many the listing holds. A
//     track the server sends no date for has the zero time.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) DatedTracks(
	ctx context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.DatedTrack], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.DatedTrack]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Tracks(ctx, s.userID, &catalog.TrackQuery{
		Offset: query.Offset, Limit: query.Limit, Sort: catalog.TrackArtist, Reversed: false,
	})
	if err != nil {
		return catalog.Page[catalog.DatedTrack]{}, err
	}

	return catalog.Page[catalog.DatedTrack]{
		Items: catalog.Dated(items, s.track, (*api.Item).Added,
			func(item *api.Item) string { return item.SortName }), Total: total, Skipped: 0,
	}, nil
}

// Playlists returns one page of the playlists the user may play, in the query's order.
//
// The server sorts and pages them the newest first or by name. It sorts by no entry count, so for
// the most entries first gofi reads every playlist in pages, sorts them, and cuts the page.
//
// Each playlist's Ref is its item ID. The Ref opens the playlist's tracks and fetches its primary
// image as cover art.
//
// Jellyfin names no owner, so every Owner is "".
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page and its order, one of the three the server's playlists list in.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, each with its length and its entry count,
//     videos included, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery] or [catalog.ErrUnsupportedSort] before any call, or the call
//     failure.
func (s *server) Playlists(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckPlaylistQuery(query, playlistSorts())
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	if query.Sort == catalog.PlaylistTracks {
		return s.playlistsByCount(ctx, query)
	}

	items, total, err := s.client.Playlists(ctx, s.userID, &query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	return catalog.Page[catalog.Playlist]{Items: catalog.Convert(items, s.playlist), Total: total, Skipped: 0}, nil
}

// PlaylistTracks returns a playlist's audio entries in playlist order, with the streams an album's
// tracks have. Videos in the playlist are left out, and each track's Ref is its item ID.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist's item ID.
//
// Returns:
//   - []catalog.Track: the playable tracks.
//   - error: [api.ErrNotFound] for a playlist the server does not have, or for an empty ID without
//     a request, or the call failure.
func (s *server) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	return s.tracksOf(ctx, playlist, s.client.PlaylistTracks)
}

// playlistsByCount returns one page of every playlist the user may play, the most entries first.
//
// gofi sorts them from every playlist the server lists, read in pages.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, and how many there are.
//   - error: the call failure.
func (s *server) playlistsByCount(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	items, err := s.client.AllPlaylists(ctx, s.userID)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	dated := catalog.Convert(items, func(item *api.Item) catalog.DatedPlaylist {
		return catalog.DatedPlaylist{Created: time.Time{}, Changed: time.Time{}, Playlist: s.playlist(item)}
	})

	sorted, err := catalog.SortPlaylists(dated, query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	return catalog.Page[catalog.Playlist]{
		Items: catalog.PageItems(sorted, query.Offset, query.Limit), Total: len(sorted), Skipped: 0,
	}, nil
}

// playlist turns a playlist item into a listed playlist.
//
// Parameters:
//   - item: the playlist item.
//
// Returns:
//   - catalog.Playlist: the playlist, whose Ref is its item ID.
func (s *server) playlist(item *api.Item) catalog.Playlist {
	return catalog.Playlist{
		Source: s.key, Ref: item.ID, Title: item.Name, Owner: "", Count: item.ChildCount,
		Duration: item.PlaylistLength(),
		Smart:    false, ReadOnly: false,
	}
}

// playlistSorts returns the orders a Jellyfin server's playlists list in, the default first.
//
// They are the newest first, which is the default, then by name, and the most entries first.
// Recently changed is left out until a real server shows what the ItemSortBy value
// DateLastContentAdded means for a playlist.
//
// Returns:
//   - []catalog.PlaylistSort: the orders, in a new slice.
func playlistSorts() []catalog.PlaylistSort {
	return []catalog.PlaylistSort{catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistTracks}
}

// decades lists the decades the user's albums come from, newest first, each by its first year.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - []int: the decades.
//   - error: the call failure.
func (s *server) decades(ctx context.Context) ([]int, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	years, err := s.client.AlbumYears(ctx, s.userID)
	if err != nil {
		return nil, err
	}

	var decades []int

	for _, year := range years {
		if year > 0 {
			decades = append(decades, catalog.DecadeOf(year))
		}
	}

	slices.Sort(decades)
	slices.Reverse(decades)

	return slices.Compact(decades), nil
}

// genres lists the genres of the user's albums without repeats, in the order every genre menu lists
// them. That is by name ignoring case, and then exactly.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - []string: the genres.
//   - error: the call failure.
func (s *server) genres(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	genres, err := s.client.AlbumGenres(ctx, s.userID)
	if err != nil {
		return nil, err
	}

	return catalog.SortGenres(genres), nil
}
