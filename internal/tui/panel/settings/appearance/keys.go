// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Key handles a key press while the section's controls have focus.
//
// Enter keeps the pick. Esc puts back the kept pick, and is left to the caller when there is
// nothing to put back. From either control, "i" requests the Import theme dialog. The "n" key
// requests the theme editor with a copy of the theme under the cursor, and "e" requests the theme
// editor on it. In the theme list the movement keys move the cursor and preview the theme under
// it. Down past the last theme moves to the Auto, Dark and Light choice. There, left and right
// preview another appearance and up goes back to the list.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, the terminal background request when auto is
//     chosen, or nil.
//   - bool: whether the view used the key. Every key the section has no use for is left to the
//     caller.
func (s *State) Key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.keep(), true
	case keymap.Esc:
		return nil, s.Revert()
	default:
		if cmd, ok := s.themeAsk(key); ok {
			return cmd, true
		}

		if s.focus == focusAppearance {
			return s.choiceKey(key)
		}

		if key == keymap.Left || key == keymap.Right {
			return nil, true
		}

		return nil, s.themeKey(key)
	}
}

// choiceKey handles a key press while the Auto, Dark and Light choice has focus.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the terminal background request when auto is chosen, or nil.
//   - bool: whether the view used the key.
func (s *State) choiceKey(key string) (tea.Cmd, bool) {
	modes := theme.Modes()
	at := max(slices.Index(modes, s.pick.Mode), 0)

	switch key {
	case keymap.Up, keymap.ListUp:
		s.focus = focusThemes

		return nil, true
	case keymap.Left, keymap.ListLeft:
		return s.choose(modes[max(at-1, 0)]), true
	case keymap.Right, keymap.ListRight:
		return s.choose(modes[min(at+1, len(modes)-1)]), true
	default:
		return nil, false
	}
}

// copyAsk returns the command that requests the theme editor with a copy of the theme under the
// cursor.
//
// Returns:
//   - tea.Cmd: the ask, or nil while no theme is under the cursor.
func (s *State) copyAsk() tea.Cmd {
	chosen, ok := s.current()
	if !ok {
		return nil
	}

	return ask.Ask(ask.EditThemeMsg{Theme: chosen, InPlace: false})
}

// editAsk returns the command that requests the theme editor on the theme under the cursor.
//
// The editor changes a theme the user saved itself, and a built-in theme only as a copy.
//
// Returns:
//   - tea.Cmd: the ask, or nil while no theme is under the cursor.
func (s *State) editAsk() tea.Cmd {
	chosen, ok := s.current()
	if !ok {
		return nil
	}

	return ask.Ask(ask.EditThemeMsg{Theme: chosen, InPlace: !theme.IsBuiltin(chosen.ID)})
}

// themeAsk returns the command that requests the dialog of one of the Appearance section's keys
// from the caller: "i" for the Import theme dialog, "n" for the theme editor with a copy of the
// theme under the cursor, and "e" for the theme editor on it. The editor changes a theme the user
// saved itself, and a built-in theme only as a copy.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command, which delivers the ask.
//   - bool: whether the key requests a dialog.
func (s *State) themeAsk(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Import:
		return ask.Ask(ask.ImportThemeMsg{}), true
	case keymap.New:
		return s.copyAsk(), true
	case keymap.Edit:
		return s.editAsk(), true
	default:
		return nil, false
	}
}

// themeKey handles a key press while the theme list has focus.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the view used the key.
func (s *State) themeKey(key string) bool {
	switch key {
	case keymap.Up, keymap.ListUp, keymap.ListTop, keymap.Home, keymap.ListBottom, keymap.End, keymap.PageUp,
		keymap.PageDown:
	case keymap.Down, keymap.ListDown:
		if s.list.Cursor >= len(s.choices)-1 {
			s.focus = focusAppearance

			return true
		}
	default:
		return false
	}

	cursor := paging.Moved(s.list.Cursor, len(s.choices), s.rows, key)
	if cursor == s.list.Cursor || len(s.choices) == 0 {
		return true
	}

	s.list.Cursor = cursor
	s.list.Offset = s.listOffset(s.rows)
	s.pick = s.resolver.PickFor(s.choices[cursor].theme, s.chosen)
	s.apply(s.pick.Name, s.pick.Mode)

	return true
}
