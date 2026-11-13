// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// ThemeRowZone is a row of the theme list.
type ThemeRowZone struct {
	// Index is the row's place in the list.
	Index int
}

// AppearanceZone is a choice of the Auto, Dark and Light choice.
type AppearanceZone struct {
	// Mode is the ui.appearance value the choice picks.
	Mode string
}

// ExportZone is the Export… button, which exports the theme under the cursor.
type ExportZone struct{}

// NewThemeZone is the New theme… button, which asks the caller for the theme editor with a copy
// of the theme under the cursor.
type NewThemeZone struct{}

// ImportThemeZone is the Import… button, which asks the caller for the Import theme dialog.
type ImportThemeZone struct{}

// Add lists a theme just imported and previews it. Then it keeps the theme, as enter keeps a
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
	s.deps.Apply(s.pick.Name, s.pick.Mode)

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

// Offer adds themes to the end of the theme list, leaving the pick and the cursor as they are.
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
	s.deps.Apply(s.pick.Name, s.pick.Mode)

	return s.keep()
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
	s.deps.Apply(s.pick.Name, s.pick.Mode)

	return true
}

// Stored takes the pick the settings hold after a change made elsewhere, such as through gofi
// config set. The view puts that pick back when it closes without keeping another.
//
// Parameters:
//   - pick: the pick the settings hold.
func (s *State) Stored(pick theme.Pick) {
	s.kept = pick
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
func (s *State) choose(mode string) tea.Cmd {
	if mode == s.pick.Mode {
		return nil
	}

	s.pick.Mode, s.chosen = mode, mode

	if chosen, ok := s.Current(); ok {
		if family, found := theme.FamilyOf(chosen.ID); found {
			s.pick.Name = family.ID
		}
	}

	s.follow()
	s.deps.Apply(s.pick.Name, s.pick.Mode)

	if mode == theme.ModeAuto {
		return tea.RequestBackgroundColor
	}

	return nil
}

// clickAppearance handles a click on a zone of the Appearance section. A theme row moves the focus
// to the theme list and previews the theme, as moving the cursor to it does. An appearance moves
// the focus to the choice and previews it, as the arrow keys do there. Export… exports the theme
// under the cursor. New theme… and Import… ask the caller for their dialogs.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the terminal background request when auto is chosen, the export, the ask for a
//     dialog, or nil.
//   - bool: whether the zone is one of the Appearance section's.
func (s *State) clickAppearance(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case ThemeRowZone:
		s.point(zone.Index)

		return nil, true
	case AppearanceZone:
		s.focus, s.listFocus = focusAppearance, false

		return s.choose(zone.Mode), true
	case ExportZone:
		return s.Export(), true
	case NewThemeZone:
		return s.editAsk(false), true
	case ImportThemeZone:
		return ask.Ask(ask.ImportThemeMsg{}), true
	default:
		return nil, false
	}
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

	if s.deps.KeepPick == nil {
		return nil
	}

	return s.deps.KeepPick(s.pick)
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

// point moves the focus to the theme list and the cursor to a row a click picked. It previews the
// row's theme, as a key that moves the cursor along the theme list does.
//
// Parameters:
//   - at: the row.
func (s *State) point(at int) {
	s.focus, s.listFocus = focusThemes, false

	if at == s.list.Cursor || at < 0 || at >= len(s.choices) {
		return
	}

	s.list.Cursor = at
	s.list.Offset = s.listOffset(s.rows)
	s.pick = s.resolver.PickFor(s.choices[at].theme, s.chosen)
	s.deps.Apply(s.pick.Name, s.pick.Mode)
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
