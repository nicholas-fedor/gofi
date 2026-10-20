// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// The ORDER BY terms of the album orders, over the albums table. Each ends with
// [artistOrder], so every page of a listing is stable. Names compare ignoring ASCII case, and
// then exactly.
const (
	// artistOrder lists the albums by artist and then title.
	artistOrder = "a.who COLLATE NOCASE, a.album COLLATE NOCASE, a.who, a.album"
	// addedOrder lists the albums with the latest change to any of their files first.
	addedOrder = "a.added DESC, " + artistOrder
	// nameOrder lists the albums by title.
	nameOrder = "a.album COLLATE NOCASE, a.album, " + artistOrder
	// yearOrder lists the albums by the latest year of their tracks, the year an album carries,
	// oldest first and then by title. Albums without a year have year 0, so they come first.
	yearOrder = "a.year, " + nameOrder
)

// AlbumSorts returns the album orders [Catalog.Albums] supports, in menu order: recently
// added, name, artist and year. The index keeps no play counts, so [sources.SortPlays] is not
// among them, and neither is [sources.SortRandom].
//
// Returns:
//   - []sources.AlbumSort: the orders, in a new slice.
func AlbumSorts() []sources.AlbumSort {
	return []sources.AlbumSort{sources.SortAdded, sources.SortName, sources.SortArtist, sources.SortYear}
}

// albumOrderBy returns the ORDER BY terms that list albums in sort, grouped by the artist they
// are filed under, aliased who, and their title.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - string: the terms.
//   - error: [sources.ErrUnsupportedSort] for an order the catalog does not support.
func albumOrderBy(sort sources.AlbumSort) (string, error) {
	switch sort {
	case sources.SortAdded:
		return addedOrder, nil
	case sources.SortName:
		return nameOrder, nil
	case sources.SortArtist:
		return artistOrder, nil
	case sources.SortYear:
		return yearOrder, nil
	default:
		return "", fmt.Errorf("%w: local files have no %s order", sources.ErrUnsupportedSort, sort)
	}
}
