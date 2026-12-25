// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Wrap returns a copy of a connection with its browser and each of its listings answered through
// one cache in front of them.
//
// The cache keeps answers up to a limit of rows, each for a time to live. An answer the connection makes
// from a [Kept] value goes stale with that value when it goes stale first.
//
// The connection is [source.Monitored] behind the cache, so an answer from the cache does not change the
// copy's ServiceStatus.
//
// The listings are the connection's artists, its tracks, and its playlists. A listing the
// connection lacks is nil in the copy too.
//
// The copy's Refresh runs the connection's own Refresh, such as a server's Forget, then drops every
// kept answer, listings included. The copy's Test refreshes first, so what it reads is new. Each change
// the copy's Editor makes drops the kept playlists and their tracks.
//
// Parameters:
//   - conn: the connection whose browser and listings answer what the cache does not hold, which
//     stays as it is.
//   - ttl: how long an answer is fresh, such as [DefaultTTL].
//   - rows: the most rows the kept answers may contain at once, such as [DefaultRows].
//
// Returns:
//   - source.Connection: a copy of conn, answered through the cache.
func Wrap(conn *source.Connection, ttl time.Duration, rows int) source.Connection {
	wrapped := source.Monitored(conn)
	cached := newBrowser(wrapped.Browser, ttl, rows)

	cached.artists, cached.tracks, cached.playlists = wrapped.Artists, wrapped.Tracks, wrapped.Lists

	forget, test := wrapped.Refresh, wrapped.Test
	refresh := func() {
		if forget != nil {
			forget()
		}

		// A call made while the connection forgets can get an old answer. Dropping the answers last
		// drops that one too.
		cached.refresh()
	}

	wrapped.Browser, wrapped.Refresh = cached, refresh

	if test != nil {
		wrapped.Test = func(ctx context.Context) (source.Tested, error) {
			refresh()

			return test(ctx)
		}
	}

	if conn.Artists != nil {
		wrapped.Artists = cached
	}

	if conn.Tracks != nil {
		wrapped.Tracks = cached
	}

	if conn.Lists != nil {
		wrapped.Lists = cached
	}

	if conn.Editor != nil {
		wrapped.Editor = &editor{next: conn.Editor, cache: cached}
	}

	return wrapped
}

// Artists returns one page of the artists behind the cache, which [Wrap] has only for a connection
// that lists its artists. It answers from the cache when it holds a fresh answer for the same query
// in the same order.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page. The caller may change its artists.
//   - error: the failure the listing behind the cache returned.
func (b *browser) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	var req request

	req.kind, req.artists = kindArtists, query

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().artists, nil
	}

	ctx = recording(ctx)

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

// Tracks returns one page of the tracks behind the cache, which [Wrap] has only for a connection
// that lists its tracks. It answers from the cache when it holds a fresh answer for the same query
// in the same order.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Track]: the page. The caller may change its tracks.
//   - error: the failure the listing behind the cache returned.
func (b *browser) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	var req request

	req.kind, req.tracks = kindTracks, query

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().trackPage, nil
	}

	ctx = recording(ctx)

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
// connection that lists its playlists. It answers from the cache when the cache has a fresh answer
// to the same query.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the page. The caller may change its playlists.
//   - error: the failure the listing behind the cache returned.
func (b *browser) Playlists(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	var req request

	req.kind, req.playlists = kindPlaylists, query

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().playlists, nil
	}

	ctx = recording(ctx)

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

// PlaylistTracks returns the tracks of the playlist whose Ref is playlist.
//
// [Wrap] has it only for a connection that lists its playlists. It answers from the cache when it
// holds a fresh answer. A playlist's tracks are never returned for an album with the same Ref.
//
// Parameters:
//   - ctx: bounds the call to the listing behind the cache.
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - []catalog.Track: the tracks. The caller may change them.
//   - error: the failure the listing behind the cache returned.
func (b *browser) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	return b.trackList(ctx, kindPlaylistTracks, playlist, b.playlists.PlaylistTracks)
}
