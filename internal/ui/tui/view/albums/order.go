// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// order is the order of the Albums view's listing, as its sort menu chooses it, and the orders the
// active source offers. The orders chosen stay for the session: one for every album of a source,
// and one for an artist's albums. Favorites only lists the source's favorite albums alone, while
// gofi keeps favorites.
type order struct {
	// offered are the orders the active source lists albums in, in menu order.
	offered []media.AlbumSort
	// all is the order chosen for every album of a source.
	all media.AlbumSort
	// artist is the order chosen for one artist's albums.
	artist media.AlbumSort
	// favorites reports whether Favorites only is chosen for every album of a source, rather than
	// every album in the order chosen.
	favorites bool
}

// newOrder returns the session's orders at their defaults, with no orders offered yet. The
// defaults are recently added for every album and year for an artist's albums.
//
// Returns:
//   - order: the orders.
func newOrder() order {
	return order{offered: nil, all: media.SortAdded, artist: media.SortYear, favorites: false}
}

// chosen returns the order chosen for a listing, which stays for the session.
//
// Parameters:
//   - filter: the listing's artist filter. While it is set, the listing holds one artist's
//     albums, which have an order of their own.
//
// Returns:
//   - media.AlbumSort: the order.
func (o *order) chosen(filter Artist) media.AlbumSort {
	if filter.Ref != "" {
		return o.artist
	}

	return o.all
}

// favoritesOnly reports whether a listing holds the active source's favorite albums alone, as
// Favorites only lists every album of a source.
//
// Parameters:
//   - filter: the listing's artist filter. One artist's albums list in an order alone.
//   - liked: whether gofi keeps favorites, so Favorites only is offered.
//
// Returns:
//   - bool: whether the listing holds the favorites alone.
func (o *order) favoritesOnly(filter Artist, liked bool) bool {
	return o.favorites && liked && filter.Ref == ""
}

// inUse returns the order a listing uses: the order chosen for it when the active source offers
// that order, and recently added otherwise. The choice is kept, so it comes back once a source
// that offers it is active.
//
// Parameters:
//   - filter: the listing's artist filter, which picks the order chosen for one artist's albums
//     while it is set.
//
// Returns:
//   - media.AlbumSort: the order.
func (o *order) inUse(filter Artist) media.AlbumSort {
	return o.supported(o.chosen(filter))
}

// offer takes the orders the active source lists albums in. A source that names none offers
// recently added alone, which every source supports.
//
// Parameters:
//   - orders: the source's orders, in menu order, which offer copies.
func (o *order) offer(orders []media.AlbumSort) {
	o.offered = slices.Clone(orders)
	if len(o.offered) == 0 {
		o.offered = []media.AlbumSort{media.SortAdded}
	}
}

// supported returns an order when the active source offers it, and recently added otherwise.
//
// Parameters:
//   - chosen: the chosen order.
//
// Returns:
//   - media.AlbumSort: the order to list in.
func (o *order) supported(chosen media.AlbumSort) media.AlbumSort {
	if slices.Contains(o.offered, chosen) {
		return chosen
	}

	return media.SortAdded
}
