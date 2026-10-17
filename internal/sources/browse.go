// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
)

// Browser lists a source's albums and their tracks live, one page at a time. Every source that
// can be browsed implements it.
//
// The refs it returns are opaque to callers and never carry credentials. A source attaches its
// credentials only when [Source.Open] opens a stream.
//
//nolint:iface // Browser is the plug-in contract. Its implementers and consumers live in other packages.
type Browser interface {
	// Albums returns one page of the source's albums, in the order q.Sort names. When q.Artist
	// is set, the page holds only the albums of the artist whose Ref it is, in the same order. A
	// page shorter than q.Limit ends the listing, and an offset at or past the end returns an
	// empty page. A [SortRandom] listing holds a single page, as [SortRandom] describes.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Album]: the albums, with the full count of the listing or [TotalUnknown].
	//   - error: [ErrUnsupportedSort] for an order the source does not support, or the failure
	//     to list the albums.
	Albums(ctx context.Context, q AlbumQuery) (Page[Album], error)
	// AlbumTracks returns the playable tracks of the album whose Ref is album, in disc and track
	// order. Tracks the source cannot open are left out, unless the source is an
	// [AvailabilityChecker], which keeps them and says how much of each it plays.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - album: the Ref of the album.
	//
	// Returns:
	//   - []Track: the tracks.
	//   - error: the failure to list the tracks.
	AlbumTracks(ctx context.Context, album string) ([]Track, error)
}

// AlbumQuery selects one page of albums for [Browser.Albums].
type AlbumQuery struct {
	// Artist is the Ref of the artist whose albums to list, or "" for every album.
	Artist string
	// Offset is how many albums of the listing come before the page.
	Offset int
	// Limit is the most albums the page holds.
	Limit int
	// Sort is the order of the listing. The zero value, [SortAdded], lists the most recently
	// added albums first.
	Sort AlbumSort
}

// Page is one page of a listing, such as the albums [Browser.Albums] returns.
type Page[T any] struct {
	// Items are the page's entries in listing order. A page holds fewer than its query asked for
	// only at the end of the listing.
	Items []T
	// Total is how many entries the whole listing holds, or [TotalUnknown] when the source does
	// not say.
	Total int
}

// TotalUnknown is the [Page.Total] of a listing whose source does not report its size.
const TotalUnknown = -1

// ErrBadAlbumQuery is returned by [Browser.Albums] for a negative offset or a limit below 1.
var ErrBadAlbumQuery = errors.New("invalid album query")
