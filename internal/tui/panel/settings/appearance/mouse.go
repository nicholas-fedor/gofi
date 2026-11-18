// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// ThemeRowZone is a row of the theme list.
type ThemeRowZone struct {
	// Index is the row's place in the list.
	Index int
}

// ChoiceZone is a choice of the Auto, Dark and Light choice.
type ChoiceZone struct {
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

// Click handles a click on a zone of the Appearance section.
//
// A theme row moves the focus to the theme list and previews the theme, as moving the cursor to it
// does. An appearance moves the focus to the choice and previews it, as the arrow keys do there.
// Export… exports the theme under the cursor. New theme… and Import… ask the caller for their
// dialogs.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the terminal background request when auto is chosen, the export, the ask for a
//     dialog, or nil.
//   - bool: whether the zone is one of the Appearance section's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case ThemeRowZone:
		s.point(zone.Index)

		return nil, true
	case ChoiceZone:
		s.focus = focusAppearance

		return s.choose(zone.Mode), true
	case ExportZone:
		return s.Export(), true
	case NewThemeZone:
		return s.copyAsk(), true
	case ImportThemeZone:
		return ask.Ask(ask.ImportThemeMsg{}), true
	default:
		return nil, false
	}
}

// DoubleClick handles a double-click on a theme row, which keeps the theme, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil.
//   - bool: whether the zone is a theme row.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(ThemeRowZone)
	if !ok {
		return nil, false
	}

	s.point(zone.Index)

	return s.keep(), true
}

// Scroll handles a step of the wheel over a theme row, as the arrow keys do in the theme list.
//
// It moves the focus to the theme list and its cursor, and previews the theme under it.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (s *State) Scroll(key string) {
	s.focus = focusThemes
	s.themeKey(key)
}
