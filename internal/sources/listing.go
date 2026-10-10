// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import "context"

// ArtistBrowser is a [Browser] that also lists every artist of the source, one page at a time.
// The TUI's Artists view asks for it, and a source that cannot list its artists leaves it out.
//
//nolint:iface // ArtistBrowser is a plug-in contract. Its implementers and consumers live in other packages.
type ArtistBrowser interface {
	// Artists returns one page of the source's album artists, sorted by name. A page shorter
	// than q.Limit ends the listing, and an offset at or past the end returns an empty page.
	// [Artist.Ref] selects the artist's albums through [AlbumQuery.Artist].
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Artist]: the artists, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the artists.
	Artists(ctx context.Context, q ListQuery) (Page[Artist], error)
}

// TrackBrowser is a [Browser] that also lists every track of the source, one page at a time.
// The TUI's Tracks view asks for it, and a source that cannot list its tracks leaves it out.
//
//nolint:iface // TrackBrowser is a plug-in contract. Its implementers and consumers live in other packages.
type TrackBrowser interface {
	// Tracks returns one page of the source's playable tracks. A source that sorts them itself,
	// as the local files do, sorts them by each track's own artist, the one a listed
	// [Track.Artist] names, then album, then disc and track number. A server lists them in its
	// own stable order, such as by album artist, which gofi keeps. A page shorter than q.Limit
	// ends the listing, and an offset at or past the end returns an empty page.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Track]: the tracks, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the tracks.
	Tracks(ctx context.Context, q ListQuery) (Page[Track], error)
}

// ListQuery selects one page of a listing, such as [ArtistBrowser.Artists].
type ListQuery struct {
	// Offset is how many entries of the listing come before the page.
	Offset int
	// Limit is the most entries the page holds.
	Limit int
}
