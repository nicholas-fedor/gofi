// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Browser lists a source's albums and their tracks live, one page at a time. Every source that
// can be browsed implements it.
//
// The refs it returns are opaque to callers and never carry credentials. A source attaches its
// credentials only when [Source.Open] opens a stream.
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
	Albums(ctx context.Context, q media.AlbumQuery) (media.Page[media.Album], error)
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
	AlbumTracks(ctx context.Context, album string) ([]media.Track, error)
}
