// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// sortMenu is the sort menu, which hangs under the sort picker of the Albums or the Tracks panel.
// Under the Albums panel it lists the orders the active source offers, and below a rule Favorites
// only, which lists the source's favorite albums alone, while gofi keeps favorites. Under the
// Tracks panel it lists the one order the Tracks view lists in, and Favorites only. The orders it
// chooses are the Albums view's to keep.
type sortMenu struct {
	// cursor is the position of the highlighted entry.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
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

// newSortMenu returns the sort menu closed.
//
// Returns:
//   - sortMenu: the menu.
func newSortMenu() sortMenu {
	return sortMenu{cursor: 0, open: false, liked: false}
}

// albumNames returns the entries of the menu as it hangs under the Albums panel: the name of each
// order the active source offers, and Favorites only last while the Albums view offers it.
//
// Parameters:
//   - albums: the Albums view.
//
// Returns:
//   - []string: the entries, in order.
func albumNames(albums *albumsview.State) []string {
	orders := albums.Orders()
	names := make([]string, 0, len(orders)+1)

	for _, order := range orders {
		names = append(names, sortName(order))
	}

	if albums.FavoritesOffered() {
		names = append(names, favoritesOnlyCopy)
	}

	return names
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

// sortChosen lists the open view as the sort menu's entry at a place says: the Tracks view by its
// order or its favorites alone, or the Albums tab in an order or its favorites alone.
//
// Parameters:
//   - at: the entry's place.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the new listing, or nil when it stays.
func (m *Model) sortChosen(at int) tea.Cmd {
	orders := m.view.albums.Orders()

	switch {
	case m.view.tab == tabTracks && at > 0 && m.view.sort.liked:
		return m.view.tracks.ListFavorites(m.tracksSource())
	case m.view.tab == tabTracks:
		return m.view.tracks.ListEvery(m.tracksSource())
	case at < len(orders):
		return m.view.albums.SortBy(orders[at])
	case m.view.albums.FavoritesOffered():
		return m.view.albums.ListFavorites()
	default:
		return nil
	}
}

// sortNames returns the entries of the open sort menu: the Tracks view's, or the Albums tab's.
//
// Returns:
//   - []string: the entries, in order.
func (m *Model) sortNames() []string {
	if m.view.tab == tabTracks {
		return m.view.sort.trackNames()
	}

	return albumNames(m.view.albums)
}
