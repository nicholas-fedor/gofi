// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// cachedPlaylists caches the playlists of the browser behind a cache, keeping its answers in
// that cache, so Refresh drops them with the rest.
type cachedPlaylists struct {
	// cache keeps the answers.
	cache *Browser
	// playlists is the browser behind the cache, which lists its playlists.
	playlists sources.PlaylistBrowser
}

// playlistCache is a [Browser] in front of a browser that also lists its playlists, but neither
// its artists nor its tracks.
type playlistCache struct {
	// Browser is the cache, which also keeps the playlist answers.
	*Browser
	// cachedPlaylists caches the playlist listing.
	cachedPlaylists
}

// artistPlaylistCache is a [Browser] in front of a browser that also lists its artists and its
// playlists.
type artistPlaylistCache struct {
	// artistCache caches the browser and its artist listing.
	artistCache
	// cachedPlaylists caches the playlist listing.
	cachedPlaylists
}

// trackPlaylistCache is a [Browser] in front of a browser that also lists its tracks and its
// playlists.
type trackPlaylistCache struct {
	// trackCache caches the browser and its track listing.
	trackCache
	// cachedPlaylists caches the playlist listing.
	cachedPlaylists
}

// fullCache is a [Browser] in front of a browser that also lists its artists, its tracks and
// its playlists, as every library server does.
type fullCache struct {
	// listingCache caches the browser and its artist and track listings.
	listingCache
	// cachedPlaylists caches the playlist listing.
	cachedPlaylists
}

// The playlist listing each wrapper takes from the embedded type, whose methods it promotes.
var _ sources.PlaylistBrowser = cachedPlaylists{cache: nil, playlists: nil}

// PlaylistTracks returns the tracks of the playlist whose Ref is playlist. It answers from the
// cache when it holds a fresh answer, and asks the browser behind it otherwise. A playlist's
// tracks never stand in for an album's with the same Ref.
//
// Parameters:
//   - ctx: bounds the call to the browser behind the cache.
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - []sources.Track: the tracks, which the caller may change.
//   - error: the failure the browser behind the cache returned.
func (c cachedPlaylists) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	req := request{ref: playlist, offset: 0, limit: 0, sort: sources.SortAdded, kind: kindPlaylistTracks}

	held, gen, ok := c.cache.lookup(req)
	if ok {
		return held.clone().tracks, nil
	}

	tracks, err := c.playlists.PlaylistTracks(ctx, playlist)
	if err != nil {
		return nil, err //nolint:wrapcheck // The cache passes the error through.
	}

	c.cache.keep(ctx, req, gen, answer{
		albums: sources.Page[sources.Album]{}, artists: sources.Page[sources.Artist]{},
		trackPage: sources.Page[sources.Track]{}, playlists: sources.Page[sources.Playlist]{}, tracks: tracks,
	})

	return tracks, nil
}

// Playlists returns one page of playlists. It answers from the cache when it holds a fresh
// answer to the same query, and asks the browser behind it otherwise.
//
// Parameters:
//   - ctx: bounds the call to the browser behind the cache.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Playlist]: the page, whose playlists the caller may change.
//   - error: the failure the browser behind the cache returned.
func (c cachedPlaylists) Playlists(
	ctx context.Context, query sources.ListQuery,
) (sources.Page[sources.Playlist], error) {
	req := request{ref: "", offset: query.Offset, limit: query.Limit, sort: sources.SortAdded, kind: kindPlaylists}

	held, gen, ok := c.cache.lookup(req)
	if ok {
		return held.clone().playlists, nil
	}

	page, err := c.playlists.Playlists(ctx, query)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err //nolint:wrapcheck // The cache passes the error through.
	}

	c.cache.keep(ctx, req, gen, answer{
		albums: sources.Page[sources.Album]{}, artists: sources.Page[sources.Artist]{},
		trackPage: sources.Page[sources.Track]{}, playlists: page, tracks: nil,
	})

	return page, nil
}

// withPlaylists returns the cache for a browser that lists its playlists, as [Wrap] does,
// offering the artist and track listings the browser offers beside them.
//
// Parameters:
//   - cached: the cache in front of the browser.
//   - playlists: the browser's playlist listing.
//   - artists: the browser's artist listing, or nil for a browser that does not list its
//     artists.
//   - tracks: the browser's track listing, or nil for a browser that does not list its tracks.
//
// Returns:
//   - sources.Browser: the cache, which implements the listings of the browser.
//
//nolint:ireturn // The listings the browser implements decide the type, which callers find by type assertion.
func withPlaylists(
	cached *Browser, playlists sources.PlaylistBrowser, artists sources.ArtistBrowser, tracks sources.TrackBrowser,
) sources.Browser {
	lists := cachedPlaylists{cache: cached, playlists: playlists}

	switch {
	case artists != nil && tracks != nil:
		return fullCache{Browser: cached, artists: artists, tracks: tracks, cachedPlaylists: lists}
	case artists != nil:
		return artistPlaylistCache{Browser: cached, artists: artists, cachedPlaylists: lists}
	case tracks != nil:
		return trackPlaylistCache{Browser: cached, tracks: tracks, cachedPlaylists: lists}
	default:
		return playlistCache{Browser: cached, cachedPlaylists: lists}
	}
}
