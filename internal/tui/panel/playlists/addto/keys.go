// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press while the menu is open.
//
// The movement keys move the cursor. Enter adds to the playlist under it. On the row that creates a
// playlist, enter asks for the New playlist dialog, which adds to the playlist it creates. Esc or
// the menu's key closes the menu. The quit keys still quit, and every other key does nothing until
// the menu closes.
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
		m.cursor = paging.Moved(m.cursor, len(m.names)+1, 0, key)
	case keymap.Enter:
		m.open = false

		if m.cursor >= len(m.names) {
			request := m.adding

			return ask.Ask(ask.NewPlaylistMsg{
				Create: nil, Then: func(name string) tea.Cmd { return m.add(name, request) },
			})
		}

		return m.add(m.names[m.cursor], m.adding)
	case keymap.Esc, keymap.AddTo, keymap.AddToShift:
		m.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}
