// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// menuOpen reports whether a menu is open: one of the open tab's part, the add source menu or the
// Add to playlist menu. Each takes every key press while it shows, and no two show together.
//
// Returns:
//   - bool: whether a menu is open.
func (vw *view) menuOpen() bool {
	return vw.menuPart() != nil || vw.sources.MenuOpen() || vw.addTo.Showing()
}

// closeMenus closes the add source and Add to playlist menus.
func (vw *view) closeMenus() {
	vw.addTo.Close()
	vw.sources.CloseMenu()
}

// menuKey hands a key press to the open menu: one of the open tab's part, the source or add source
// menu, or the menu of a picker of Browse. A part's menu leaves the quit keys to the
// global keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether a menu was open to take the key.
func (m *Model) menuKey(key string) (tea.Cmd, bool) {
	if part := m.view.menuPart(); part != nil {
		return part.Key(key, "")
	}

	switch {
	case m.view.sources.MenuOpen():
		return m.addMenuKey(key), true
	case m.view.addTo.Showing():
		return m.view.addTo.Key(key), true
	default:
		return nil, false
	}
}
