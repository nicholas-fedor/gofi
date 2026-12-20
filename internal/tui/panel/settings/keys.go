// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press while the Settings view shows. While a text setting is edited in its
// field or a picker's menu is open, the field or the menu takes the key. Otherwise the section
// list takes its keys while it has focus, and the shown section its keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, which the field takes.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view used the key. Esc in the section list, and every key the view has
//     no use for, are left to the caller.
func (s *State) Key(key, text string) (tea.Cmd, bool) {
	if s.Typing() {
		return s.typeKey(key, text)
	}

	switch {
	case s.listFocus:
		return s.listKey(key)
	case s.section == sectionAppearance:
		if cmd, ok := s.appearance.Key(key); ok {
			return cmd, true
		}

		return s.leave(key)
	case s.section == sectionLog:
		if s.logs.Key(key) {
			return nil, true
		}

		return s.leave(key)
	default:
		return s.paneKey(key, s.lines())
	}
}

// leave handles a key the Appearance section had no use for.
//
// Esc goes back to the section list, and every other key is left to the caller.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the view used the key.
func (s *State) leave(key string) (tea.Cmd, bool) {
	if key != keymap.Esc {
		return nil, false
	}

	s.listFocus = true

	return nil, true
}

// listKey handles a key press while the section list has focus. The list keys move between the
// sections and show the one under the cursor. Enter or right opens it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: what the shown section reads as it shows, or nil.
//   - bool: whether the view used the key. Esc closes the view, which the caller does.
func (s *State) listKey(key string) (tea.Cmd, bool) {
	count := int(sectionCount)

	switch key {
	case keymap.Enter, keymap.Right, keymap.ListRight:
		return s.enterSection(s.section), true
	case keymap.Left, keymap.ListLeft:
		return nil, true
	case keymap.Esc:
		return nil, false
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		return s.showSection(section(paging.Moved(int(s.section), count, count, key))), true
	}
}
