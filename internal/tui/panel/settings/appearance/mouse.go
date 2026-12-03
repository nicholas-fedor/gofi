// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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

// exportZone is the Export… button, which exports the theme under the cursor.
type exportZone struct{}

// newThemeZone is the New theme… button, which asks the caller for the theme editor with a copy
// of the theme under the cursor.
type newThemeZone struct{}

// importThemeZone is the Import… button, which asks the caller for the Import theme dialog.
type importThemeZone struct{}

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
	case exportZone:
		return s.export(), true
	case newThemeZone:
		return s.copyAsk(), true
	case importThemeZone:
		return ask.Ask(ask.ImportThemeMsg{}), true
	default:
		return nil, false
	}
}

// Context handles a right click on a theme row: it moves the cursor to the theme, as a click does,
// and gives the theme's name and the entries of its context menu: Use theme, New from this…,
// Edit… and Export….
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the theme's name and the section's entries.
//   - bool: whether the zone is a theme row.
func (s *State) Context(tag any) (view.ContextMenu, bool) {
	zone, ok := tag.(ThemeRowZone)
	if !ok {
		return view.ContextMenu{}, false
	}

	s.point(zone.Index)

	chosen, ok := s.current()
	if !ok {
		return view.ContextMenu{}, false
	}

	return view.ContextMenu{Title: chosen.Name, Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.UseThemeLabel, Key: keymap.Enter},
		{Ask: nil, Label: caption.NewFromThemeLabel, Key: keymap.New},
		{Ask: nil, Label: caption.EditLabel, Key: keymap.Edit},
		{Ask: exportMsg{}, Label: caption.ExportLabel, Key: ""},
	}, Places: nil}, true
}

// CursorZone returns the tag of the theme row under the cursor while the theme list has focus,
// whose menu the menu key opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if s.focus != focusThemes || s.list.Cursor >= len(s.choices) {
		return nil
	}

	return ThemeRowZone{Index: s.list.Cursor}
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
