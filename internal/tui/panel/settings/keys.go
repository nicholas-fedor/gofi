// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Action names what a section asks of the caller, beyond a change of a setting.
type Action int

// ActionMsg asks the caller to do what a section's button or row stands for.
type ActionMsg struct {
	// Act is the action.
	Act Action
}

// What a section asks of the caller.
const (
	// ActionOpenSources opens the Sources view.
	ActionOpenSources Action = iota + 1
	// ActionRescan scans the music folders.
	ActionRescan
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
	case s.section == SectionAppearance:
		return s.appearancePaneKey(key)
	default:
		return s.paneKey(key, s.lines())
	}
}

// appearanceKey handles a key press while the Auto, Dark and Light choice has focus.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the terminal background request when auto is chosen, or nil.
//   - bool: whether the view used the key.
func (s *State) appearanceKey(key string) (tea.Cmd, bool) {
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

// appearancePaneKey handles a key press while the Appearance section's controls have focus.
// Enter keeps the pick. Esc puts back the kept pick, or goes back to the section list when there
// is nothing to put back. From either control, i asks for the Import theme dialog. n asks for the
// theme editor with a copy of the theme under the cursor, and e asks for the theme editor on it.
// In the theme list the movement keys move the cursor and preview the theme under it. Down past
// the last theme moves to the Auto, Dark and Light choice. There, left and right preview another
// appearance and up goes back to the list.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, the terminal background request when auto is
//     chosen, or nil.
//   - bool: whether the view used the key. Every key the section has no use for is left to the
//     caller.
func (s *State) appearancePaneKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.keep(), true
	case keymap.Esc:
		if !s.Revert() {
			s.listFocus = true
		}

		return nil, true
	default:
		if cmd, ok := s.themeAsk(key); ok {
			return cmd, true
		}

		if s.focus == focusAppearance {
			return s.appearanceKey(key)
		}

		if key == keymap.Left || key == keymap.Right {
			return nil, true
		}

		return nil, s.themeKey(key)
	}
}

// editAsk returns the command that asks for the theme editor on the theme under the cursor.
//
// Parameters:
//   - own: whether the editor changes the theme itself where the user saved it.
//
// Returns:
//   - tea.Cmd: the ask, or nil while no theme is under the cursor.
func (s *State) editAsk(own bool) tea.Cmd {
	chosen, ok := s.Current()
	if !ok {
		return nil
	}

	return ask.Ask(ask.EditThemeMsg{Theme: chosen, InPlace: own && !theme.IsBuiltin(chosen.ID)})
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
		return s.OpenSection(s.section), true
	case keymap.Left, keymap.ListLeft:
		return nil, true
	case keymap.Esc:
		return nil, false
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		return s.showSection(Section(paging.Moved(int(s.section), count, count, key))), true
	}
}

// themeAsk returns the command that asks the caller for a dialog of the Appearance section's
// keys: i for the Import theme dialog, n for the theme editor with a copy of the theme under the
// cursor, and e for the theme editor on it. The editor changes a theme the user saved itself, and
// a built-in theme only as a copy.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command, which delivers the ask.
//   - bool: whether the key asks for a dialog.
func (s *State) themeAsk(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Import:
		return ask.Ask(ask.ImportThemeMsg{}), true
	case keymap.New:
		return s.editAsk(false), true
	case keymap.Edit:
		return s.editAsk(true), true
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
	s.deps.Apply(s.pick.Name, s.pick.Mode)

	return true
}

// action returns the command that asks the caller for an action.
//
// Parameters:
//   - act: the action.
//
// Returns:
//   - tea.Cmd: the command, which delivers an [ActionMsg].
func action(act Action) tea.Cmd {
	return func() tea.Msg { return ActionMsg{Act: act} }
}
