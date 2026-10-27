// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Playlists returns one page of the playlists behind the cache, which [Wrap] has only for a
// connection that lists its playlists. It answers from the cache when it holds a fresh answer
// to the same query.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - query: the page to return.
//
// Returns:
//   - media.Page[media.Playlist]: the page, whose playlists the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) Playlists(
	ctx context.Context, query media.ListQuery,
) (media.Page[media.Playlist], error) {
	req := request{ref: "", offset: query.Offset, limit: query.Limit, sort: media.SortAdded, kind: kindPlaylists}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().playlists, nil
	}

	page, err := b.playlists.Playlists(ctx, query)
	if err != nil {
		return media.Page[media.Playlist]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: media.Page[media.Album]{}, artists: media.Page[media.Artist]{},
		trackPage: media.Page[media.Track]{}, playlists: page, tracks: nil,
	})

	return page, nil
}

// PlaylistTracks returns the tracks of the playlist whose Ref is playlist, which [Wrap] has
// only for a connection that lists its playlists. It answers from the cache when it holds a
// fresh answer. A playlist's tracks never stand in for an album's with the same Ref.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - []media.Track: the tracks, which the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) PlaylistTracks(ctx context.Context, playlist string) ([]media.Track, error) {
	req := request{ref: playlist, offset: 0, limit: 0, sort: media.SortAdded, kind: kindPlaylistTracks}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().tracks, nil
	}

	tracks, err := b.playlists.PlaylistTracks(ctx, playlist)
	if err != nil {
		return nil, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: media.Page[media.Album]{}, artists: media.Page[media.Artist]{},
		trackPage: media.Page[media.Track]{}, playlists: media.Page[media.Playlist]{}, tracks: tracks,
	})

	return tracks, nil
}
