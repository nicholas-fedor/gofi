// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// The Jellyfin server lists its playlists.
var _ source.PlaylistBrowser = (*server)(nil)

// Artists returns one page of the user's album artists, sorted by name. Each artist's Ref is
// its item ID, which selects its albums through [catalog.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Artists(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.AlbumArtists(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	return catalog.Page[catalog.Artist]{Items: catalog.Convert(items, s.artist), Total: total}, nil
}

// Tracks returns one page of the user's tracks, sorted by album artist, album, disc and track.
// Each track's Ref is its item ID.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the playable tracks, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Tracks(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Tracks(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return catalog.Page[catalog.Track]{Items: catalog.Playable(items, s.track), Total: total}, nil
}

// Playlists returns one page of the playlists the user may play, sorted by name. Each
// playlist's Ref is its item ID. [server.PlaylistTracks] takes it, and [server.Art] fetches
// its primary image. Jellyfin names no owner, so every Owner is "".
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, each with its entry count and length, and
//     how many the listing holds. The count covers every entry, videos included.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Playlists(
	ctx context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Playlists(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	return catalog.Page[catalog.Playlist]{Items: catalog.Convert(items, s.playlist), Total: total}, nil
}

// PlaylistTracks returns a playlist's audio entries in playlist order, with the streams an
// album's tracks carry. Videos in the playlist are left out. Each track's Ref is its item ID,
// as an album's tracks' are.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist's item ID.
//
// Returns:
//   - []catalog.Track: the playable tracks.
//   - error: [api.ErrNotFound] for a playlist the server does not have, or for an empty ID
//     without a request. Otherwise the call failure.
func (s *server) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := s.client.PlaylistTracks(ctx, s.userID, playlist)
	if err != nil {
		return nil, err
	}

	return catalog.Playable(items, s.track), nil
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
	}
}
