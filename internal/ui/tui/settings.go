// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// themeChoice is one row of the theme list.
type themeChoice struct {
	// theme is the theme the row picks.
	theme *theme.Theme
	// mode is the appearance the row names, such as dark.
	mode string
}

// settingsFocus is the control of the Appearance section that takes the movement keys.
type settingsFocus int

// settingsDeps is what the Settings view reads and drives.
type settingsDeps struct {
	// store keeps a pick once it is kept, or is nil to keep it for the session only.
	store settingSetter
	// apply paints the whole TUI with a pick at once. The parent sets its theme and appearance
	// options to name and mode and repaints.
	apply func(name, mode string)
	// run turns work into a command that runs outside the update loop, as the model's run does.
	run runFunc
	// kept is the pick the settings hold when the view opens.
	kept themePick
	// themes are the themes to choose from, in display order.
	themes []*theme.Theme
	// detected is the terminal's appearance, which auto follows.
	detected theme.Appearance
}

// settingsState is the state of the Settings view, which shows the Appearance section. The
// cursor previews the theme under it at once. Enter keeps the pick and esc puts back the kept
// one.
type settingsState struct {
	// store keeps a pick once it is kept, or is nil to keep it for the session only.
	store settingSetter
	// apply paints the whole TUI with a pick.
	apply func(name, mode string)
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// kept is the pick the settings hold.
	kept themePick
	// pick is the pick the TUI shows now, kept or not.
	pick themePick
	// chosen is the ui.appearance value last chosen with the appearance choice, which a pick
	// made in the theme list starts from.
	chosen string
	// choices are the rows of the theme list.
	choices []themeChoice
	// resolver finds the theme a pick paints with.
	resolver themeResolver
	// list is the cursor and scroll position of the theme list.
	list list
	// rows is how many theme rows fit in the panel.
	rows int
	// focus is the control the movement keys move in.
	focus settingsFocus
}

// Controls of the Appearance section.
const (
	// focusThemes is the theme list.
	focusThemes settingsFocus = iota + 1
	// focusAppearance is the Auto, Dark and Light choice.
	focusAppearance
)

// newSettingsState returns the Settings view with the cursor on the theme the kept pick paints
// with, and the theme list focused.
//
// Parameters:
//   - deps: the store, the paint and run funcs, the kept pick, the themes and the terminal's
//     appearance.
//
// Returns:
//   - *settingsState: the view, showing the kept pick.
func newSettingsState(deps *settingsDeps) *settingsState {
	choices := make([]themeChoice, 0, len(deps.themes))
	for _, each := range deps.themes {
		choices = append(choices, themeChoice{theme: each, mode: each.Appearance.String()})
	}

	state := &settingsState{
		store:    deps.store,
		apply:    deps.apply,
		run:      deps.run,
		kept:     deps.kept,
		pick:     deps.kept,
		chosen:   deps.kept.mode,
		resolver: themeResolver{themes: slices.Clone(deps.themes), detected: deps.detected},
		choices:  choices,
		list:     list{cursor: 0, offset: 0},
		rows:     len(choices),
		focus:    focusThemes,
	}

	state.follow()

	return state
}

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
	case upKey, "k":
		s.focus = focusThemes

		return nil, true
	case leftKey, "h":
		return s.choose(modes[max(at-1, 0)]), true
	case rightKey, "l":
		return s.choose(modes[min(at+1, len(modes)-1)]), true
	default:
		return nil, false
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
	if s.list.cursor >= len(s.choices) {
		return themeChoice{theme: nil, mode: ""}, false
	}

	return s.choices[s.list.cursor], true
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
		s.list.cursor = row
	}

	s.list.offset = s.scroll(s.rows)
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

// key handles a key press while the Settings view shows. Enter keeps the pick, and esc puts
// back the kept pick. In the theme list the movement keys move the cursor and preview the theme
// under it, and down past the last theme moves to the Auto, Dark and Light choice. There, left
// and right preview another appearance and up goes back to the list.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the write of a kept pick, the terminal background request when auto is chosen,
//     or nil.
//   - bool: whether the view used the key. Esc with nothing to put back, and every key the view
//     has no use for, are left to the parent.
func (s *settingsState) key(key string) (tea.Cmd, bool) {
	switch key {
	case enterKey:
		return s.keep(), true
	case escKey:
		return nil, s.revert()
	case themeImportKey:
		return func() tea.Msg { return importThemeMsg{} }, true
	default:
		if s.focus == focusAppearance {
			return s.appearanceKey(key)
		}

		return nil, s.themeKey(key)
	}
}

// resize fits the theme list to a main panel of height rows.
//
// Parameters:
//   - height: the height of the main panel, border included.
func (s *settingsState) resize(height int) {
	s.rows = themeRows(height, len(s.choices))
	s.list.offset = s.scroll(s.rows)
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
	return max(min(scrolled(s.list.offset, s.list.cursor, rows), len(s.choices)-rows), 0)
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
	case upKey, "k", "g", "home", "G", "end", "pgup", "pgdown":
	case downKey, "j":
		if s.list.cursor >= len(s.choices)-1 {
			s.focus = focusAppearance

			return true
		}
	default:
		return false
	}

	cursor := moved(s.list.cursor, len(s.choices), s.rows, key)
	if cursor == s.list.cursor || len(s.choices) == 0 {
		return true
	}

	s.list.cursor = cursor
	s.list.offset = s.scroll(s.rows)
	s.pick = s.resolver.pickFor(s.choices[cursor].theme, s.chosen)
	s.apply(s.pick.name, s.pick.mode)

	return true
}
