// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// sortMenuKey opens and closes the sort menu, as the keymap and help overlay boards bind it, beside
// ctrl+s, which opens the source menu.
const sortMenuKey = "ctrl+o"

// menuOpen reports whether the source, sort or add source menu, or the menu of a picker of the
// Radio view's Browse, is open. Each takes every key press while it shows, and no two show
// together.
//
// Returns:
//   - bool: whether a menu is open.
func (vw *view) menuOpen() bool {
	return vw.menu.open || vw.sort.open || vw.adding.open || vw.radio.picking()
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
	case m.view.adding.open:
		return m.addPress(key), true
	case m.view.radio.picking():
		return m.view.radio.browse.pickKey(key), true
	default:
		return nil, false
	}
}

// sortAllowed reports whether the sort menu opens: on the Albums tab, in the list and the grid,
// whose panel has the sort picker, but not in the album detail.
//
// Returns:
//   - bool: whether the open view has a sort picker.
func (m *Model) sortAllowed() bool {
	return m.view.tab == tabAlbums && m.view.shelf.detail == nil
}

// openSort opens the sort menu with the cursor on the order in use, and closes the source menu,
// which never shows with it.
func (m *Model) openSort() {
	menu := &m.view.sort

	m.view.menu.open = false
	menu.cursor = max(slices.Index(menu.orders, menu.inUse(m.view.artist)), 0)
	menu.open = true
}

// sortPress handles a key press while the sort menu is open. The movement keys move the cursor,
// enter lists the albums in the order under it, and esc or sortMenuKey closes the menu.
// sourceMenuKey opens the source menu in its place. The quit keys still quit, and every other key
// does nothing until the menu closes.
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
	case "q", quitKey:
		return tea.Quit
	case upKey, "k", downKey, "j":
		menu.cursor = moved(menu.cursor, len(menu.orders), 0, key)
	case enterKey:
		menu.open = false

		if menu.cursor < len(menu.orders) {
			return m.sortBy(menu.orders[menu.cursor])
		}
	case escKey, sortMenuKey:
		menu.open = false
	case sourceMenuKey:
		menu.open = false

		m.openMenu()
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// sortBy chooses the order of the listing the Albums tab shows: every album of the active
// source, or the artist's albums while the artist filter is set. The choice stays for the
// session. When the order in use changes, the active source is listed again from the top in a
// new generation, as a source switch does, which cancels the requests made in the order before
// it. The artist filter stays.
//
// Parameters:
//   - order: the chosen order.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the new order, or nil when the order in use
//     stays the same.
func (m *Model) sortBy(order sources.AlbumSort) tea.Cmd {
	menu := &m.view.sort
	before := menu.inUse(m.view.artist)

	if m.view.artist.set() {
		menu.artist = order
	} else {
		menu.all = order
	}

	if menu.inUse(m.view.artist) == before {
		return nil
	}

	m.lineup.bump()
	m.showSource()

	return m.loadAlbums()
}
