// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Exporter writes a theme as gofi TOML, as gofi theme export does. Its calls run outside the
// update loop.
type Exporter interface {
	// ExportTheme writes a theme and returns the path of the file.
	ExportTheme(ctx context.Context, th *theme.Theme) (string, error)
}

// Deps is what the Appearance section reads, keeps and paints with outside the Settings view.
type Deps struct {
	// Exporter writes the theme under the cursor for Export…, or is nil to write none.
	Exporter Exporter
	// KeepPick keeps a pick in the settings, or is nil to keep it for the session only.
	KeepPick func(pick theme.Pick) tea.Cmd
	// Apply paints the whole TUI with a pick at once. The caller sets its theme and appearance
	// to name and mode and repaints.
	Apply func(name, mode string)
	// Kept is the pick stored in the settings when the view opens.
	Kept theme.Pick
	// Themes are the themes to choose from, in display order.
	Themes []*theme.Theme
	// Detected is the terminal's appearance, which auto follows.
	Detected theme.Appearance
}

// State is the Appearance section, which holds the theme list with its cursor and the pick it
// previews.
//
// The cursor previews the theme under it at once. Enter keeps the pick and esc puts back the kept
// one.
//
// It holds no lock, so only the update loop may use it. Its calls run outside the loop and hand
// their outcome back as messages for the caller.
type State struct {
	// rt is how the section's work runs.
	rt *view.Runtime
	// exporter writes the theme under the cursor, or is nil.
	exporter Exporter
	// keepPick keeps a pick in the settings, or is nil.
	keepPick func(pick theme.Pick) tea.Cmd
	// apply paints the whole TUI with a pick.
	apply func(name, mode string)
	// kept is the pick stored in the settings.
	kept theme.Pick
	// pick is the pick the TUI shows now, kept or not.
	pick theme.Pick
	// chosen is the ui.appearance value last chosen with the appearance choice, which a pick
	// made in the theme list starts from.
	chosen string
	// choices are the rows of the theme list.
	choices []themeChoice
	// resolver finds the theme a pick paints with.
	resolver theme.Resolver
	// list is the cursor and scroll position of the theme list.
	list paging.Position
	// rows is how many theme rows fit in the panel.
	rows int
	// focus is the control of the section the movement keys move in.
	focus appearanceFocus
}

// themeChoice is one row of the theme list.
type themeChoice struct {
	// theme is the theme the row picks.
	theme *theme.Theme
	// mode is the appearance the row names, such as dark.
	mode string
}

// focus is where the Settings view's focus is, as the Appearance section draws itself.
type focus int

// appearanceFocus is the control of the Appearance section that takes the movement keys.
type appearanceFocus int

// Where the Settings view's focus is.
const (
	// FocusList is the Settings view's section list, so no control of the section has focus.
	FocusList focus = iota + 1
	// FocusSection is the section's own controls.
	FocusSection
)

// Controls of the Appearance section.
const (
	// focusThemes is the theme list.
	focusThemes appearanceFocus = iota + 1
	// focusAppearance is the Auto, Dark and Light choice.
	focusAppearance
)

// New returns the Appearance section with the theme list focused and the cursor on the theme the
// kept pick paints with.
//
// Parameters:
//   - rt: how the section's work runs.
//   - deps: what the section reads, keeps and paints with, the kept pick, the themes and the
//     terminal's appearance.
//
// Returns:
//   - *State: the section, showing the kept pick.
func New(rt *view.Runtime, deps *Deps) *State {
	choices := make([]themeChoice, 0, len(deps.Themes))
	for _, each := range deps.Themes {
		choices = append(choices, themeChoice{theme: each, mode: each.Appearance.String()})
	}

	state := &State{
		rt: rt, exporter: deps.Exporter, keepPick: deps.KeepPick, apply: deps.Apply,
		kept: deps.Kept, pick: deps.Kept, chosen: deps.Kept.Mode, choices: choices,
		resolver: theme.Resolver{Themes: slices.Clone(deps.Themes), Detected: deps.Detected},
		list:     paging.Position{Cursor: 0, Offset: 0, Free: false}, rows: len(choices), focus: focusThemes,
	}

	state.follow()

	return state
}

// Add lists a newly imported theme and previews it. Then it keeps the theme, as enter keeps a
// theme.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil.
func (s *State) Add(th *theme.Theme) tea.Cmd {
	s.choices = append(s.choices, themeChoice{theme: th, mode: th.Appearance.String()})
	s.resolver.Themes = append(slices.Clone(s.resolver.Themes), th)
	s.pick = s.resolver.PickFor(th, s.chosen)

	s.follow()
	s.apply(s.pick.Name, s.pick.Mode)

	return s.keep()
}

// Detect takes the terminal's appearance when it changes. It moves the cursor to the theme the
// pick now paints with, as the caller's repaint does.
//
// Parameters:
//   - appearance: the terminal's appearance.
func (s *State) Detect(appearance theme.Appearance) {
	s.resolver.Detected = appearance
	s.follow()
}

// FocusThemes moves the section's focus to the theme list, as the Settings view does when it opens
// the section.
func (s *State) FocusThemes() {
	s.focus = focusThemes
}

// Offer adds themes to the end of the theme list. The pick and the cursor do not change.
//
// Parameters:
//   - added: the themes, which the list does not have yet.
func (s *State) Offer(added []*theme.Theme) {
	for _, th := range added {
		s.choices = append(s.choices, themeChoice{theme: th, mode: th.Appearance.String()})
	}

	s.resolver.Themes = append(slices.Clone(s.resolver.Themes), added...)
}

// Put lists a theme the theme editor saved. The theme takes the place of the theme of its ID when
// the list has one, and goes at the end otherwise. Put paints with the theme and keeps it as the
// theme in use, as enter keeps a theme. The cursor moves to it.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil when it is kept already.
func (s *State) Put(th *theme.Theme) tea.Cmd {
	at := slices.IndexFunc(s.choices, func(each themeChoice) bool { return each.theme.ID == th.ID })
	if at < 0 {
		return s.Add(th)
	}

	s.choices[at] = themeChoice{theme: th, mode: th.Appearance.String()}
	s.resolver.Themes = theme.With(s.resolver.Themes, th)
	s.pick = s.resolver.PickFor(th, s.chosen)

	s.follow()
	s.apply(s.pick.Name, s.pick.Mode)

	return s.keep()
}

// Resize fits the theme list to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
func (s *State) Resize(area layout.Rect) {
	s.rows = themeRows(area.Height, len(s.choices))
	s.list.Offset = s.listOffset(s.rows)
}

// Revert puts back the kept pick and paints with it. The caller calls it when the view closes
// some other way than enter.
//
// Returns:
//   - bool: whether a preview was put back.
func (s *State) Revert() bool {
	if s.pick == s.kept {
		return false
	}

	s.pick, s.chosen = s.kept, s.kept.Mode
	s.follow()
	s.apply(s.pick.Name, s.pick.Mode)

	return true
}

// Stored takes the pick the settings have after a change made elsewhere, such as through
// "gofi config set". The view puts that pick back when it closes without keeping another.
//
// Parameters:
//   - pick: the pick the settings have.
func (s *State) Stored(pick theme.Pick) {
	s.kept = pick
}

// choose previews another appearance. The pick takes the family of the theme under the cursor as
// its name, when the theme has one. The appearance then selects one of the family's variants.
//
// Parameters:
//   - mode: the ui.appearance value.
//
// Returns:
//   - tea.Cmd: the terminal background request when the value is "auto", or nil. The terminal's
//     reply gives its appearance.
func (s *State) choose(mode string) tea.Cmd {
	if mode == s.pick.Mode {
		return nil
	}

	s.pick.Mode, s.chosen = mode, mode

	if chosen, ok := s.current(); ok {
		if family, found := theme.FamilyOf(chosen.ID); found {
			s.pick.Name = family.ID
		}
	}

	s.follow()
	s.apply(s.pick.Name, s.pick.Mode)

	if mode == theme.ModeAuto {
		return tea.RequestBackgroundColor
	}

	return nil
}

// follow moves the cursor to the theme the pick paints with and keeps it in view.
func (s *State) follow() {
	if row := s.rowOf(s.pick); row >= 0 {
		s.list.Cursor = row
	}

	s.list.Offset = s.listOffset(s.rows)
}

// keep makes the pick the kept one and keeps it in the settings, when the view can.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil when it is kept already or there is
//     nothing to keep it with.
func (s *State) keep() tea.Cmd {
	if s.pick == s.kept {
		return nil
	}

	s.kept, s.chosen = s.pick, s.pick.Mode

	if s.keepPick == nil {
		return nil
	}

	return s.keepPick(s.pick)
}

// listOffset returns the first visible theme row that keeps the cursor in view and leaves no blank
// rows below the last theme.
//
// Parameters:
//   - rows: how many theme rows show.
//
// Returns:
//   - int: the first visible row.
func (s *State) listOffset(rows int) int {
	return paging.Scrolled(s.list.Offset, s.list.Cursor, rows, len(s.choices))
}

// paneFocus returns the control of the section that has focus.
//
// Parameters:
//   - focus: where the Settings view's focus is.
//
// Returns:
//   - appearanceFocus: the control, or 0 while the section list has focus.
func (s *State) paneFocus(focus focus) appearanceFocus {
	if focus == FocusList {
		return 0
	}

	return s.focus
}

// point moves the focus to the theme list and the cursor to a row a click picked. It previews the
// row's theme, as a key that moves the cursor along the theme list does.
//
// Parameters:
//   - at: the row.
func (s *State) point(at int) {
	s.focus = focusThemes

	if at == s.list.Cursor || at < 0 || at >= len(s.choices) {
		return
	}

	s.list.Cursor = at
	s.list.Offset = s.listOffset(s.rows)
	s.pick = s.resolver.PickFor(s.choices[at].theme, s.chosen)
	s.apply(s.pick.Name, s.pick.Mode)
}

// rowOf returns the row of the theme a pick paints with.
//
// Parameters:
//   - pick: the pick.
//
// Returns:
//   - int: the row, or -1 when no row holds the theme.
func (s *State) rowOf(pick theme.Pick) int {
	chosen, ok := s.resolver.Resolve(pick)
	if !ok {
		return -1
	}

	return slices.IndexFunc(s.choices, func(each themeChoice) bool { return each.theme == chosen })
}
