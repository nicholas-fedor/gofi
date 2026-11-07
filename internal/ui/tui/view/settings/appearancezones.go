// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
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
		return view.Ask(view.ImportThemeMsg{}), true
	default:
		return nil, false
	}
}
