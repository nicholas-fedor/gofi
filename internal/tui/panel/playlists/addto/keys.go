// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press while the menu is open.
//
// The movement keys move the cursor, and enter adds to the playlist under it, one of gofi's own or
// one of the row's server's.
//
// On a row that creates a playlist, enter asks for the New playlist dialog. The dialog creates the
// playlist with what the menu adds.
//
// Esc or the menu's key closes the menu. The quit keys still quit, and every other key does nothing
// until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the add, the ask, tea.Quit for a quit key, or nil.
func (m *Menu) Key(key string) tea.Cmd {
	switch key {
	case keymap.Close, keymap.Quit:
		return tea.Quit
	case keymap.Up, keymap.ListUp, keymap.Down, keymap.ListDown:
		m.cursor = paging.Moved(m.cursor, len(m.entries), 0, key)
	case keymap.Enter:
		m.open = false

		if m.cursor >= len(m.entries) {
			return nil
		}

		chosen := m.entries[m.cursor]

		switch chosen.kind {
		case addServer:
			return m.addTo(chosen, m.adding)
		case newOwn, newServer:
			return m.askNew(chosen.kind)
		default:
			return m.add(chosen.name, m.adding)
		}
	case keymap.Esc, keymap.AddTo, keymap.AddToShift:
		m.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}
