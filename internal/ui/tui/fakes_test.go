// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// fakeBrowser is a source's browser that serves a listing from memory and records what it is
// asked, along with the error of the context each call ran under. Its calls fail with the
// context's error once the context ends, as a server's would.
type fakeBrowser struct {
	// err fails every call when set.
	err error
	// listing holds the albums, most recently added first.
	listing []sources.Album
	// byArtist holds the albums of each artist, by the artist's Ref. A query for an artist lists
	// them, with their count as the total.
	byArtist map[string][]sources.Album
	// tracks are the tracks AlbumTracks returns for any album.
	tracks []sources.Track
	// queries records the album queries, in order.
	queries []sources.AlbumQuery
	// albumCtxErrs records the error of the context of each Albums call when it was made.
	albumCtxErrs []error
	// refs records the album refs AlbumTracks was asked for, in order.
	refs []string
	// trackCtxErrs records the error of the context of each AlbumTracks call when it was made.
	trackCtxErrs []error
	// total is the total Albums reports, or [sources.TotalUnknown].
	total int
}

// fakeBrowser serves the browsing tests.
var _ sources.Browser = (*fakeBrowser)(nil)

// AlbumTracks records the call and returns the tracks.
//
// Parameters:
//   - ctx: the context, whose error is recorded.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: the context's error, or err.
func (f *fakeBrowser) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	f.refs = append(f.refs, album)
	f.trackCtxErrs = append(f.trackCtxErrs, ctx.Err())

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if f.err != nil {
		return nil, f.err
	}

	return f.tracks, nil
}

// Albums records the query and returns its page of the listing, or of the artist's albums when
// the query names an artist.
//
// Parameters:
//   - ctx: the context, whose error is recorded.
//   - q: the page, which is recorded.
//
// Returns:
//   - sources.Page[sources.Album]: the page, with total as its total.
//   - error: the context's error, or err.
func (f *fakeBrowser) Albums(ctx context.Context, q sources.AlbumQuery) (sources.Page[sources.Album], error) {
	f.queries = append(f.queries, q)
	f.albumCtxErrs = append(f.albumCtxErrs, ctx.Err())

	if ctx.Err() != nil {
		return sources.Page[sources.Album]{Items: nil, Total: 0}, ctx.Err()
	}

	if f.err != nil {
		return sources.Page[sources.Album]{Items: nil, Total: 0}, f.err
	}

	listing, total := f.listing, f.total
	if q.Artist != "" {
		listing = f.byArtist[q.Artist]
		total = len(listing)
	}

	first := min(q.Offset, len(listing))
	last := min(first+q.Limit, len(listing))

	return sources.Page[sources.Album]{Items: listing[first:last], Total: total}, nil
}

// offsets returns the offsets of the album queries, in order.
//
// Returns:
//   - []int: the offsets.
func (f *fakeBrowser) offsets() []int {
	all := make([]int, 0, len(f.queries))
	for _, q := range f.queries {
		all = append(all, q.Offset)
	}

	return all
}

// listingBrowser returns a browser of length albums of the server with key that reports total.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - total: the total Albums reports, or [sources.TotalUnknown].
//
// Returns:
//   - *fakeBrowser: the browser.
func listingBrowser(key string, length, total int) *fakeBrowser {
	return &fakeBrowser{
		err: nil, listing: boardListing(key, length, 0, nil), byArtist: nil, tracks: nil, queries: nil,
		albumCtxErrs: nil, refs: nil, trackCtxErrs: nil, total: total,
	}
}

// refreshingBrowser is a source's browser that keeps answers as a cache does, so ctrl+r has
// something to empty. It counts the calls to Refresh and serves its calls from the fake.
type refreshingBrowser struct {
	*fakeBrowser

	// refreshes counts the calls to Refresh.
	refreshes int
}

// Refresh counts the call.
func (r *refreshingBrowser) Refresh() {
	r.refreshes++
}
