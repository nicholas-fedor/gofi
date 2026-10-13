// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// artistCache is a [Browser] in front of a browser that also lists its artists.
type artistCache struct {
	// Browser is the cache, which also keeps the listing pages.
	*Browser

	// artists is the browser behind the cache, which lists its artists.
	artists sources.ArtistBrowser
}

// trackCache is a [Browser] in front of a browser that also lists its tracks.
type trackCache struct {
	// Browser is the cache, which also keeps the listing pages.
	*Browser

	// tracks is the browser behind the cache, which lists its tracks.
	tracks sources.TrackBrowser
}

// listingCache is a [Browser] in front of a browser that also lists its artists and its
// tracks.
type listingCache struct {
	// Browser is the cache, which also keeps the listing pages.
	*Browser

	// artists is the browser behind the cache, which lists its artists.
	artists sources.ArtistBrowser
	// tracks is the browser behind the cache, which lists its tracks.
	tracks sources.TrackBrowser
}

// Each wrapper caches the listings of the browser behind it.
var (
	_ sources.ArtistBrowser = artistCache{Browser: nil, artists: nil}
	_ sources.TrackBrowser  = trackCache{Browser: nil, tracks: nil}
	_ sources.ArtistBrowser = listingCache{Browser: nil, artists: nil, tracks: nil}
	_ sources.TrackBrowser  = listingCache{Browser: nil, artists: nil, tracks: nil}
)

// Wrap returns a cache in front of next, as [New] does, that also caches the optional listings
// next implements: [sources.ArtistBrowser], [sources.TrackBrowser] and
// [sources.PlaylistBrowser]. The cache implements each of them only when next does, so a type
// assertion on it answers as one on next would. Like a [Browser], it has a Refresh method that
// drops every kept answer, listings included.
//
// Parameters:
//   - next: the browser that answers what the cache does not hold.
//   - ttl: how long an answer stays fresh, such as [DefaultTTL].
//   - size: the most answers kept at once, such as [DefaultSize].
//
// Returns:
//   - sources.Browser: the cache, which implements the listings of next.
//
//nolint:ireturn // The listings next implements decide the type, which callers find by type assertion.
func Wrap(next sources.Browser, ttl time.Duration, size int) sources.Browser {
	cached := New(next, ttl, size)
	artists, listsArtists := next.(sources.ArtistBrowser)
	tracks, listsTracks := next.(sources.TrackBrowser)

	if playlists, ok := next.(sources.PlaylistBrowser); ok {
		return withPlaylists(cached, playlists, artists, tracks)
	}

	switch {
	case listsArtists && listsTracks:
		return listingCache{Browser: cached, artists: artists, tracks: tracks}
	case listsArtists:
		return artistCache{Browser: cached, artists: artists}
	case listsTracks:
		return trackCache{Browser: cached, tracks: tracks}
	default:
		return cached
	}
}

// Artists returns one page of artists. It answers from the cache when it holds a fresh answer
// to the same query, and asks the browser behind it otherwise.
//
// Parameters:
//   - ctx: bounds the call to the browser behind the cache.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Artist]: the page, whose artists the caller may change.
//   - error: the failure the browser behind the cache returned.
func (c artistCache) Artists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	return c.listArtists(ctx, c.artists, query)
}

// Tracks returns one page of tracks. It answers from the cache when it holds a fresh answer to
// the same query, and asks the browser behind it otherwise.
//
// Parameters:
//   - ctx: bounds the call to the browser behind the cache.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Track]: the page, whose tracks the caller may change.
//   - error: the failure the browser behind the cache returned.
func (c trackCache) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	return c.listTracks(ctx, c.tracks, query)
}

// Artists returns one page of artists. It answers from the cache when it holds a fresh answer
// to the same query, and asks the browser behind it otherwise.
//
// Parameters:
//   - ctx: bounds the call to the browser behind the cache.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Artist]: the page, whose artists the caller may change.
//   - error: the failure the browser behind the cache returned.
func (c listingCache) Artists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	return c.listArtists(ctx, c.artists, query)
}

// Tracks returns one page of tracks. It answers from the cache when it holds a fresh answer to
// the same query, and asks the browser behind it otherwise.
//
// Parameters:
//   - ctx: bounds the call to the browser behind the cache.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Track]: the page, whose tracks the caller may change.
//   - error: the failure the browser behind the cache returned.
func (c listingCache) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	return c.listTracks(ctx, c.tracks, query)
}

// listArtists returns one page of the artists of lister, which is the browser behind the
// cache. It answers from the cache when it holds a fresh answer to the same query.
//
// Parameters:
//   - ctx: bounds the call to lister.
//   - lister: the browser behind the cache.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Artist]: the page, whose artists the caller may change.
//   - error: the failure lister returned.
func (b *Browser) listArtists(
	ctx context.Context, lister sources.ArtistBrowser, query sources.ListQuery,
) (sources.Page[sources.Artist], error) {
	req := request{ref: "", offset: query.Offset, limit: query.Limit, sort: sources.SortAdded, kind: kindArtists}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().artists, nil
	}

	page, err := lister.Artists(ctx, query)
	if err != nil {
		return sources.Page[sources.Artist]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: sources.Page[sources.Album]{}, artists: page, trackPage: sources.Page[sources.Track]{},
		playlists: sources.Page[sources.Playlist]{}, tracks: nil,
	})

	return page, nil
}

// listTracks returns one page of the tracks of lister, which is the browser behind the cache.
// It answers from the cache when it holds a fresh answer to the same query.
//
// Parameters:
//   - ctx: bounds the call to lister.
//   - lister: the browser behind the cache.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Track]: the page, whose tracks the caller may change.
//   - error: the failure lister returned.
func (b *Browser) listTracks(
	ctx context.Context, lister sources.TrackBrowser, query sources.ListQuery,
) (sources.Page[sources.Track], error) {
	req := request{ref: "", offset: query.Offset, limit: query.Limit, sort: sources.SortAdded, kind: kindTracks}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().trackPage, nil
	}

	page, err := lister.Tracks(ctx, query)
	if err != nil {
		return sources.Page[sources.Track]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	b.keep(ctx, req, gen, answer{
		albums: sources.Page[sources.Album]{}, artists: sources.Page[sources.Artist]{}, trackPage: page,
		playlists: sources.Page[sources.Playlist]{}, tracks: nil,
	})

	return page, nil
}
