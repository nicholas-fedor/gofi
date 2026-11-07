// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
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
//   - media.Page[media.Artist]: the page, whose artists the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) Artists(ctx context.Context, query media.ListQuery) (media.Page[media.Artist], error) {
	req := request{ref: "", offset: query.Offset, limit: query.Limit, sort: media.SortAdded, kind: kindArtists}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().artists, nil
	}

	page, err := b.artists.Artists(ctx, query)
	if err != nil {
		return media.Page[media.Artist]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: media.Page[media.Album]{}, artists: page, trackPage: media.Page[media.Track]{},
		playlists: media.Page[media.Playlist]{}, tracks: nil,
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
//   - media.Page[media.Track]: the page, whose tracks the caller may change.
//   - error: the failure the listing behind the cache returned.
func (b *Browser) Tracks(ctx context.Context, query media.ListQuery) (media.Page[media.Track], error) {
	req := request{ref: "", offset: query.Offset, limit: query.Limit, sort: media.SortAdded, kind: kindTracks}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().trackPage, nil
	}

	page, err := b.tracks.Tracks(ctx, query)
	if err != nil {
		return media.Page[media.Track]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: media.Page[media.Album]{}, artists: media.Page[media.Artist]{}, trackPage: page,
		playlists: media.Page[media.Playlist]{}, tracks: nil,
	})

	return page, nil
}
