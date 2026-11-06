// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// sortMenu is the sort menu, which hangs under the sort picker of the Albums panel. It lists the
// orders the active source offers. While gofi keeps favorites, Favorites only follows below a rule
// and lists the source's favorite albums alone. The orders it chooses are the Albums view's to
// keep.
type sortMenu struct {
	// cursor is the position of the highlighted entry.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// newSortMenu returns the sort menu closed.
//
// Returns:
//   - sortMenu: the menu.
func newSortMenu() sortMenu {
	return sortMenu{cursor: 0, open: false}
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
		names = append(names, caption.FavoritesOnly)
	}

	return names
}

// sortName returns the name the sort picker and the sort menu give an order.
//
// Parameters:
//   - order: the order.
//
// Returns:
//   - string: the name, such as Recently added or Most played.
func sortName(order media.AlbumSort) string {
	switch order {
	case media.SortAdded:
		return "Recently added"
	case media.SortName:
		return "Name"
	case media.SortArtist:
		return "Artist"
	case media.SortYear:
		return "Year"
	case media.SortPlays:
		return "Most played"
	case media.SortRandom:
		return "Random"
	default:
		return order.String()
	}
}

// sortChosen lists the open view as the sort menu's entry at a place says, through the open
// tab's entry.
//
// Parameters:
//   - at: the entry's place.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the new listing, or nil when it stays.
func (m *Model) sortChosen(at int) tea.Cmd {
	spec := m.view.spec(m.view.tab)
	if spec.sortChosen == nil {
		return nil
	}

	return spec.sortChosen(m, at)
}

// sortNames returns the entries of the open sort menu, through the open tab's entry.
//
// Returns:
//   - []string: the entries, in order, or nil for a tab without a sort menu.
func (m *Model) sortNames() []string {
	spec := m.view.spec(m.view.tab)
	if spec.sortNames == nil {
		return nil
	}

	return spec.sortNames(m)
}

// albumSortChosen lists the Albums tab as the sort menu's entry at a place says: in an order, or
// its favorites alone.
//
// Parameters:
//   - at: the entry's place.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the new listing, or nil when it stays.
func (m *Model) albumSortChosen(at int) tea.Cmd {
	orders := m.view.albums.Orders()

	switch {
	case at < len(orders):
		return m.view.albums.SortBy(orders[at])
	case m.view.albums.FavoritesOffered():
		return m.view.albums.ListFavorites()
	default:
		return nil
	}
}
