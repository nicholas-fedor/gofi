// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// The Jellyfin server lists its playlists.
var _ sources.PlaylistBrowser = (*jellyfinServer)(nil)

// Playlists returns one page of the playlists the user may play, sorted by name. Each
// playlist's Ref is its item ID, which [jellyfinServer.PlaylistTracks] takes, and whose primary
// image [jellyfinServer.Art] fetches. Jellyfin names no owner, so every Owner is "".
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Playlist]: the playlists, each with its entry count and length, and
//     how many the listing holds. The count covers every entry, videos included.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *jellyfinServer) Playlists(
	ctx context.Context, query sources.ListQuery,
) (sources.Page[sources.Playlist], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Playlists(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Page[sources.Playlist]{Items: listing.Convert(items, s.playlist), Total: total}, nil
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
//   - []sources.Track: the playable tracks.
//   - error: [jellyfin.ErrNotFound] for an empty ID, which sends no request, or for a playlist
//     the server does not have, or the call failure.
func (s *jellyfinServer) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := s.client.PlaylistTracks(ctx, s.userID, playlist)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return listing.Playable(items, s.track), nil
}

// playlist turns a playlist item into a listed playlist.
//
// Parameters:
//   - item: the playlist item.
//
// Returns:
//   - sources.Playlist: the playlist, whose Ref is its item ID.
func (s *jellyfinServer) playlist(item *jellyfin.Item) sources.Playlist {
	return sources.Playlist{
		Source: s.key, Ref: item.ID, Title: item.Name, Owner: "", Count: item.ChildCount,
		Duration: item.PlaylistLength(),
	}
}
