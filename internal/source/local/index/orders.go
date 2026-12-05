// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// orderTerms are the ORDER BY terms of an album order, run its own way and the other way.
type orderTerms struct {
	// forward lists the albums the order's own way.
	forward string
	// backward lists the albums the other way.
	backward string
}

// The ORDER BY terms of the album orders, over the albums table. Each ends with the artist
// order below, so every page of a listing is stable. Names compare ignoring ASCII case, and
// then exactly. An album missing what an order sorts by comes after every album that has it.
const (
	// artistOrder lists the albums by artist and then title, the albums without an artist last.
	artistOrder = "a.who = '', a.who COLLATE NOCASE, a.album COLLATE NOCASE, a.who, a.album"
	// addedOrder lists the albums with the latest change to any of their files first.
	addedOrder = "a.added DESC, " + artistOrder
	// nameOrder lists the albums by title, the albums without a title last.
	nameOrder = "a.album = '', a.album COLLATE NOCASE, a.album, " + artistOrder
	// yearOrder lists the albums by the latest year of their tracks, which is the year an album
	// carries. It lists the oldest first and then by title. Albums without a year have year 0,
	// and come last.
	yearOrder = "a.year = 0, a.year, " + nameOrder
)

// The ORDER BY terms of the album orders run the other way. The albums missing what an order
// sorts by still come last, and ties still break by artist and title A to Z.
const (
	// artistReversed lists the albums by artist from Z to A, each artist's albums by title.
	artistReversed = "a.who = '', a.who COLLATE NOCASE DESC, a.who DESC, a.album COLLATE NOCASE, a.album"
	// addedReversed lists the albums with the earliest latest change to their files first.
	addedReversed = "a.added = 0, a.added, " + artistOrder
	// nameReversed lists the albums by title from Z to A.
	nameReversed = "a.album = '', a.album COLLATE NOCASE DESC, a.album DESC, " + artistOrder
	// yearReversed lists the albums by year with the newest first, and then by title.
	yearReversed = "a.year = 0, a.year DESC, " + nameOrder
)

// albumSorts returns the album orders [Catalog.Albums] supports, in menu order: recently
// added, name, artist and year, each of which runs both ways. The index keeps no play counts, so
// [catalog.SortPlays] is not among them. Neither is [catalog.SortRandom].
//
// Returns:
//   - []catalog.AlbumSort: the orders, in a new slice.
func albumSorts() []catalog.AlbumSort {
	return []catalog.AlbumSort{catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear}
}

// albumOrderBy returns the ORDER BY terms that list albums in a query's order, either way,
// grouped by the artist they are filed under, aliased who, and their title.
//
// Parameters:
//   - query: the listing, whose order and direction are read.
//
// Returns:
//   - string: the terms.
//   - error: [catalog.ErrUnsupportedSort] for an order the catalog does not support.
func albumOrderBy(query *catalog.AlbumQuery) (string, error) {
	var terms orderTerms

	switch query.Sort {
	case catalog.SortAdded:
		terms = orderTerms{forward: addedOrder, backward: addedReversed}
	case catalog.SortName:
		terms = orderTerms{forward: nameOrder, backward: nameReversed}
	case catalog.SortArtist:
		terms = orderTerms{forward: artistOrder, backward: artistReversed}
	case catalog.SortYear:
		terms = orderTerms{forward: yearOrder, backward: yearReversed}
	default:
		return "", fmt.Errorf("%w: local files have no %s order", catalog.ErrUnsupportedSort, query.Sort)
	}

	if query.Reversed {
		return terms.backward, nil
	}

	return terms.forward, nil
}
