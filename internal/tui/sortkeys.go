// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// closeMenus closes the Add to playlist menu. The parts' menus close as a layout without the main
// panel resizes them.
func (vw *view) closeMenus() {
	vw.addTo.Close()
}

// menuKey hands a key press to the open menu: one of the open tab's part, or the Add to playlist
// menu. A part's menu leaves the quit keys to the global keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether a menu was open to take the key.
func (m *Model) menuKey(key string) (tea.Cmd, bool) {
	if part := m.view.cover.Menu(); part != nil {
		return part.Key(key, "")
	}

	switch {
	case m.view.addTo.Showing():
		return m.view.addTo.Key(key), true
	default:
		return nil, false
	}
}
