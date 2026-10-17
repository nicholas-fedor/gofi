// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// sortMenu is the order of the Albums tab's listing and the sort menu that changes it. The menu
// hangs under the sort picker of the Albums panel and lists the orders the active source offers,
// and below a rule Favorites only, which lists the source's favorite albums alone, while gofi
// keeps favorites. The orders chosen in it stay for the session: one for every album of a
// source, and one for an artist's albums. The menu also hangs under the Tracks panel's sort
// picker, where it lists the one order the Tracks view lists in, and Favorites only.
type sortMenu struct {
	// orders are the orders the active source lists albums in, in menu order.
	orders []sources.AlbumSort
	// all is the order chosen for every album of a source.
	all sources.AlbumSort
	// artist is the order chosen for one artist's albums.
	artist sources.AlbumSort
	// cursor is the position of the highlighted entry, len(orders) for Favorites only.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
	// favorites reports whether the Albums tab lists the active source's favorite albums alone,
	// rather than every album in the order chosen.
	favorites bool
	// liked reports whether the menu offers Favorites only, as it does while gofi keeps favorites.
	liked bool
}

// Names of the sort menu's entries and of the sort picker.
const (
	// favoritesOnlyCopy is the sort menu's entry, and the sort picker's name, of a listing of the
	// favorites alone, from the sort menu and favorites boards.
	favoritesOnlyCopy = "Favorites only"
	// trackSortLabel names the order of the Tracks view's listing: the local files by each track's
	// own artist, as the Artist column shows it, and a server's tracks in the server's own order,
	// as [sources.TrackBrowser] describes.
	trackSortLabel = "Artist"
)

// newSortMenu returns the sort menu closed, with no orders offered yet, and the session's orders
// at their defaults: recently added for every album, and year for an artist's albums, as the
// Albums boards show them.
//
// Returns:
//   - sortMenu: the menu.
func newSortMenu() sortMenu {
	return sortMenu{
		orders: nil, all: sources.SortAdded, artist: sources.SortYear, cursor: 0, open: false, favorites: false,
		liked: false,
	}
}

// artistOrder returns the order one artist's albums list in on the active source, as the Albums
// tab lists them while its artist filter is set: the order chosen for an artist's albums when the
// source offers it, and recently added otherwise. The Artists view lists its albums in it too.
//
// Returns:
//   - sources.AlbumSort: the order.
func (s *sortMenu) artistOrder() sources.AlbumSort {
	return s.offered(s.artist)
}

// chosen returns the order chosen for a listing, which stays for the session.
//
// Parameters:
//   - filter: the listing's artist filter. While it is set, the listing holds one artist's
//     albums, which have an order of their own.
//
// Returns:
//   - sources.AlbumSort: the order.
func (s *sortMenu) chosen(filter artistFilter) sources.AlbumSort {
	if filter.set() {
		return s.artist
	}

	return s.all
}

// favoritesOnly reports whether a listing holds the active source's favorite albums alone, as
// Favorites only lists every album of a source.
//
// Parameters:
//   - filter: the listing's artist filter. One artist's albums list in an order alone.
//
// Returns:
//   - bool: whether the listing holds the favorites alone.
func (s *sortMenu) favoritesOnly(filter artistFilter) bool {
	return s.favorites && s.liked && !filter.set()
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
//   - sources.AlbumSort: the order.
func (s *sortMenu) inUse(filter artistFilter) sources.AlbumSort {
	return s.offered(s.chosen(filter))
}

// names returns the entries of the menu as it hangs under the Albums panel: the name of each
// order, and Favorites only last while the menu offers it for the listing.
//
// Parameters:
//   - filter: the listing's artist filter. One artist's albums offer no Favorites only.
//
// Returns:
//   - []string: the entries, in order.
func (s *sortMenu) names(filter artistFilter) []string {
	names := make([]string, 0, len(s.orders)+1)
	for _, order := range s.orders {
		names = append(names, sortName(order))
	}

	if s.liked && !filter.set() {
		names = append(names, favoritesOnlyCopy)
	}

	return names
}

// offer takes the orders the active source lists albums in, which the menu lists. A source that
// names none offers recently added alone, which every source supports.
//
// Parameters:
//   - orders: the source's orders, in menu order, which offer copies.
func (s *sortMenu) offer(orders []sources.AlbumSort) {
	s.orders = slices.Clone(orders)
	if len(s.orders) == 0 {
		s.orders = []sources.AlbumSort{sources.SortAdded}
	}
}

// offered returns an order when the active source offers it, and recently added otherwise.
//
// Parameters:
//   - order: the chosen order.
//
// Returns:
//   - sources.AlbumSort: the order to list in.
func (s *sortMenu) offered(order sources.AlbumSort) sources.AlbumSort {
	if slices.Contains(s.orders, order) {
		return order
	}

	return sources.SortAdded
}

// samples reports whether a listing holds one random sample, which says nothing of how many
// albums the source holds, as [sources.SortRandom] describes.
//
// Parameters:
//   - filter: the listing's artist filter.
//
// Returns:
//   - bool: whether the order in use is random.
func (s *sortMenu) samples(filter artistFilter) bool {
	return s.inUse(filter) == sources.SortRandom
}

// trackNames returns the entries of the menu as it hangs under the Tracks panel: the one order
// the Tracks view lists in, and Favorites only while the menu offers it.
//
// Returns:
//   - []string: the entries, in order.
func (s *sortMenu) trackNames() []string {
	if s.liked {
		return []string{trackSortLabel, favoritesOnlyCopy}
	}

	return []string{trackSortLabel}
}

// sortName returns the name the sort picker and the sort menu give an order.
//
// Parameters:
//   - order: the order.
//
// Returns:
//   - string: the name, such as Recently added or Most played.
func sortName(order sources.AlbumSort) string {
	switch order {
	case sources.SortAdded:
		return "Recently added"
	case sources.SortName:
		return "Name"
	case sources.SortArtist:
		return "Artist"
	case sources.SortYear:
		return "Year"
	case sources.SortPlays:
		return "Most played"
	case sources.SortRandom:
		return "Random"
	default:
		return order.String()
	}
}
