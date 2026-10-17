// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// appearanceKey handles a key press while the Auto, Dark and Light choice has focus.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the terminal background request when auto is chosen, or nil.
//   - bool: whether the view used the key.
func (s *settingsState) appearanceKey(key string) (tea.Cmd, bool) {
	modes := appearanceModes()
	at := max(slices.Index(modes, s.pick.mode), 0)

	switch key {
	case keymap.Up, "k":
		s.focus = focusThemes

		return nil, true
	case keymap.Left, "h":
		return s.choose(modes[max(at-1, 0)]), true
	case keymap.Right, "l":
		return s.choose(modes[min(at+1, len(modes)-1)]), true
	default:
		return nil, false
	}
}

// appearancePaneKey handles a key press while the Appearance section's controls have focus.
// Enter keeps the pick, and esc puts back the kept pick, or goes back to the section list when
// there is nothing to put back. i, n and e ask for the dialogs themeAsk names, from either
// control. In the theme list the movement keys move the cursor and preview the theme under it,
// and down past the last theme moves to the Auto, Dark and Light choice. There, left and right
// preview another appearance and up goes back to the list.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the write of a kept pick, the terminal background request when auto is chosen,
//     or nil.
//   - bool: whether the view used the key. Every key the section has no use for is left to the
//     parent.
func (s *settingsState) appearancePaneKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.keep(), true
	case keymap.Esc:
		if !s.revert() {
			s.listFocus = true
		}

		return nil, true
	default:
		if ask, ok := themeAsk(key); ok {
			return ask, true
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

// choose previews another appearance. The pick names the family of the theme under the cursor,
// when it has one, so the appearance picks between the family's variants.
//
// Parameters:
//   - mode: the ui.appearance value.
//
// Returns:
//   - tea.Cmd: the terminal background request when mode is auto, which the terminal answers
//     with its appearance, or nil.
func (s *settingsState) choose(mode string) tea.Cmd {
	if mode == s.pick.mode {
		return nil
	}

	s.pick.mode, s.chosen = mode, mode

	if chosen, ok := s.current(); ok {
		if family, found := familyOf(chosen.theme.ID); found {
			s.pick.name = family.ID
		}
	}

	s.follow()
	s.apply(s.pick.name, s.pick.mode)

	if mode == appearanceAuto {
		return tea.RequestBackgroundColor
	}

	return nil
}

// current returns the row under the cursor.
//
// Returns:
//   - themeChoice: the row.
//   - bool: false when the list is empty.
func (s *settingsState) current() (themeChoice, bool) {
	if s.list.Cursor >= len(s.choices) {
		return themeChoice{theme: nil, mode: ""}, false
	}

	return s.choices[s.list.Cursor], true
}

// detect takes the terminal's appearance when it changes, and moves the cursor to the theme the
// pick now paints with, as the parent's repaint does.
//
// Parameters:
//   - appearance: the terminal's appearance.
func (s *settingsState) detect(appearance theme.Appearance) {
	s.resolver.detected = appearance
	s.follow()
}

// follow moves the cursor to the theme the pick paints with and keeps it in view.
func (s *settingsState) follow() {
	if row := s.rowOf(s.pick); row >= 0 {
		s.list.Cursor = row
	}

	s.list.Offset = s.scroll(s.rows)
}

// keep makes the pick the kept one and writes it to the settings, when the view has a store.
//
// Returns:
//   - tea.Cmd: the write, which reports a settingsSavedMsg, or nil when the pick is kept already
//     or there is no store to write it to.
func (s *settingsState) keep() tea.Cmd {
	if s.pick == s.kept {
		return nil
	}

	s.kept, s.chosen = s.pick, s.pick.mode

	pick, store := s.pick, s.store
	if store == nil {
		return nil
	}

	return s.run(func(ctx context.Context) tea.Msg {
		return settingsSavedMsg{err: savePick(ctx, store, pick)}
	})
}

// revert puts back the kept pick and paints with it. The parent calls it when the view closes
// some other way than enter.
//
// Returns:
//   - bool: whether a preview was put back.
func (s *settingsState) revert() bool {
	if s.pick == s.kept {
		return false
	}

	s.pick, s.chosen = s.kept, s.kept.mode
	s.follow()
	s.apply(s.pick.name, s.pick.mode)

	return true
}

// rowOf returns the row of the theme a pick paints with.
//
// Parameters:
//   - pick: the pick.
//
// Returns:
//   - int: the row, or -1 when no row holds the theme.
func (s *settingsState) rowOf(pick themePick) int {
	chosen, ok := s.resolver.resolve(pick)
	if !ok {
		return -1
	}

	return slices.IndexFunc(s.choices, func(each themeChoice) bool { return each.theme == chosen })
}

// scroll returns the first visible theme row that keeps the cursor in view and leaves no blank
// rows below the last theme.
//
// Parameters:
//   - rows: how many theme rows show.
//
// Returns:
//   - int: the first visible row.
func (s *settingsState) scroll(rows int) int {
	return paging.Scrolled(s.list.Offset, s.list.Cursor, rows, len(s.choices))
}

// themeKey handles a key press while the theme list has focus.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the view used the key.
func (s *settingsState) themeKey(key string) bool {
	switch key {
	case keymap.Up, "k", "g", "home", "G", "end", "pgup", "pgdown":
	case keymap.Down, "j":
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
	s.list.Offset = s.scroll(s.rows)
	s.pick = s.resolver.pickFor(s.choices[cursor].theme, s.chosen)
	s.apply(s.pick.name, s.pick.mode)

	return true
}

// themeAsk returns the command that asks the model for a dialog of the Appearance section's
// keys: i for the Import theme dialog, n for the theme editor with a copy of the theme under the
// cursor, and e for the theme editor on it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command, which delivers the ask.
//   - bool: whether the key asks for a dialog.
func themeAsk(key string) (tea.Cmd, bool) {
	switch key {
	case themeImportKey:
		return func() tea.Msg { return importThemeMsg{} }, true
	case themeNewKey:
		return func() tea.Msg { return newThemeMsg{} }, true
	case themeEditKey:
		return func() tea.Msg { return editThemeMsg{} }, true
	default:
		return nil, false
	}
}
