// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// menuOpen reports whether the source, sort, add source or Add to playlist menu, or the menu of
// a picker of the Radio view's Browse, is open. Each takes every key press while it shows, and no two show
// together.
//
// Returns:
//   - bool: whether a menu is open.
func (vw *view) menuOpen() bool {
	return vw.menu.open || vw.sort.open || vw.sources.MenuOpen() || vw.addTo.Showing() || vw.browse.Picking()
}

// closeMenus closes the source, sort, add source and Add to playlist menus, and the menu of
// Browse's open picker.
func (vw *view) closeMenus() {
	vw.menu.open, vw.sort.open = false, false
	vw.addTo.Close()
	vw.sources.CloseMenu()
	vw.browse.ClosePicker()
}

// menuKey hands a key press to the open menu: the source, sort or add source menu, or the menu
// of a picker of Browse.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether a menu was open to take the key.
func (m *Model) menuKey(key string) (tea.Cmd, bool) {
	switch {
	case m.view.menu.open:
		return m.menuPress(key), true
	case m.view.sort.open:
		return m.sortPress(key), true
	case m.view.sources.MenuOpen():
		return m.addMenuKey(key), true
	case m.view.addTo.Showing():
		return m.view.addTo.Key(key), true
	case m.view.browse.Picking():
		return m.view.browse.PickKey(key), true
	default:
		return nil, false
	}
}

// sortAllowed reports whether the sort menu opens: on the Albums tab, in the list and the grid,
// whose panel has the sort picker, but not in the album detail, and on the Tracks view while
// gofi keeps favorites, since its one order is all its menu offers besides Favorites only.
//
// Returns:
//   - bool: whether the open view has a sort picker with a menu.
func (m *Model) sortAllowed() bool {
	switch m.view.tab {
	case tabAlbums:
		return m.view.detail == nil
	case tabTracks:
		return m.view.sort.liked
	case tabArtists, tabPlaylists, tabQueue, tabRadio, tabSources:
		return false
	default:
		return false
	}
}

// openSort opens the sort menu with the cursor on the entry in use, and closes the source menu,
// which never shows with it.
func (m *Model) openSort() {
	menu := &m.view.sort

	m.view.menu.open = false
	menu.open = true

	albums := m.view.albums

	switch {
	case m.view.tab == tabTracks && m.view.tracks.FavoritesOnly():
		menu.cursor = 1
	case m.view.tab == tabTracks:
		menu.cursor = 0
	case albums.FavoritesOnly():
		menu.cursor = len(albums.Orders())
	default:
		menu.cursor = max(slices.Index(albums.Orders(), albums.Order()), 0)
	}
}

// sortPress handles a key press while the sort menu is open. The movement keys move the cursor,
// enter lists the albums or tracks as the entry under it says, and esc or keymap.SortMenu closes
// the menu. keymap.SourceMenu opens the source menu in its place. The quit keys still quit, and
// every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in a newly chosen order, tea.Quit for a quit
//     key, or nil.
func (m *Model) sortPress(key string) tea.Cmd {
	menu := &m.view.sort

	switch key {
	case keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		return tea.Quit
	case keymap.Up, "k", keymap.Down, "j":
		menu.cursor = paging.Moved(menu.cursor, len(m.sortNames()), 0, key)
	case keymap.Enter:
		menu.open = false

		return m.sortChosen(menu.cursor)
	case keymap.Esc, keymap.SortMenu:
		menu.open = false
	case keymap.SourceMenu:
		menu.open = false

		m.openMenu()
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}
