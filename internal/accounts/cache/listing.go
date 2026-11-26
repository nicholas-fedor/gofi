// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Wrap returns conn with its browser and each of its listings answered through one cache in
// front of them, which keeps answers as [New] does. The listings are its artists, its tracks and
// its playlists. A listing conn lacks stays nil. Its Refresh drops every kept answer, listings
// included.
//
// Parameters:
//   - conn: the connection whose browser and listings answer what the cache does not hold. It
//     stays as it is.
//   - ttl: how long an answer stays fresh, such as [DefaultTTL].
//   - size: the most answers kept at once, such as [DefaultSize].
//
// Returns:
//   - source.Connection: a copy of conn, answered through the cache.
func Wrap(conn *source.Connection, ttl time.Duration, size int) source.Connection {
	cached := New(conn.Browser, ttl, size)

	cached.artists, cached.tracks, cached.playlists = conn.Artists, conn.Tracks, conn.Lists

	wrapped := *conn

	wrapped.Browser, wrapped.Refresh = cached, cached.Refresh

	if conn.Artists != nil {
		wrapped.Artists = cached
	}

	if conn.Tracks != nil {
		wrapped.Tracks = cached
	}

	if conn.Lists != nil {
		wrapped.Lists = cached
	}

	return wrapped
}

// Artists returns one page of the artists behind the cache, which [Wrap] has only for a
// connection that lists its artists. It answers from the cache when it holds a fresh answer to
// the same query.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page, whose artists the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) Artists(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	req := request{
		ref: "", offset: query.Offset, limit: query.Limit, sort: catalog.SortAdded, lists: 0, kind: kindArtists,
	}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().artists, nil
	}

	page, err := b.artists.Artists(ctx, query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: catalog.Page[catalog.Album]{}, artists: page, trackPage: catalog.Page[catalog.Track]{},
		playlists: catalog.Page[catalog.Playlist]{}, tracks: nil,
	})

	return page, nil
}

// Tracks returns one page of the tracks behind the cache, which [Wrap] has only for a
// connection that lists its tracks. It answers from the cache when it holds a fresh answer to
// the same query.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Track]: the page, whose tracks the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) Tracks(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Track], error) {
	req := request{
		ref: "", offset: query.Offset, limit: query.Limit, sort: catalog.SortAdded, lists: 0, kind: kindTracks,
	}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().trackPage, nil
	}

	page, err := b.tracks.Tracks(ctx, query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: catalog.Page[catalog.Album]{}, artists: catalog.Page[catalog.Artist]{}, trackPage: page,
		playlists: catalog.Page[catalog.Playlist]{}, tracks: nil,
	})

	return page, nil
}

// Playlists returns one page of the playlists behind the cache, which [Wrap] has only for a
// connection that lists its playlists. It answers from the cache when it holds a fresh answer
// to the same query.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the page, whose playlists the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) Playlists(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	req := request{
		ref: "", offset: query.Offset, limit: query.Limit, sort: catalog.SortAdded, lists: query.Sort,
		kind: kindPlaylists,
	}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().playlists, nil
	}

	page, err := b.playlists.Playlists(ctx, query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: catalog.Page[catalog.Album]{}, artists: catalog.Page[catalog.Artist]{},
		trackPage: catalog.Page[catalog.Track]{}, playlists: page, tracks: nil,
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
//   - []catalog.Track: the tracks, which the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	req := request{ref: playlist, offset: 0, limit: 0, sort: catalog.SortAdded, lists: 0, kind: kindPlaylistTracks}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().tracks, nil
	}

	tracks, err := b.playlists.PlaylistTracks(ctx, playlist)
	if err != nil {
		return nil, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: catalog.Page[catalog.Album]{}, artists: catalog.Page[catalog.Artist]{},
		trackPage: catalog.Page[catalog.Track]{}, playlists: catalog.Page[catalog.Playlist]{}, tracks: tracks,
	})

	return tracks, nil
}
