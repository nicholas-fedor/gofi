// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/appearance"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/logs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sectionZone is a section of the section list.
type sectionZone struct {
	// at is the section.
	at section
}

// Click handles a click on one of the view's zones:
//   - A section opens, as enter does on it in the section list.
//   - A line takes the cursor.
//   - A pill is chosen.
//   - An arrow steps its stepper.
//   - A button is pressed.
//   - A theme row is previewed.
//   - An appearance is chosen.
//   - Export… exports the theme under the cursor.
//
// A click puts back a field being edited first, as esc does. A click on the Terminal picker opens
// its menu, or closes it when open. A click on an entry of the open menu chooses it, and a click
// outside the menu closes it.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	s.edit = nil

	if cmd, ok := s.clickMenu(tag); ok {
		return cmd, true
	}

	s.menu = nil

	switch zone := tag.(type) {
	case sectionZone:
		return s.enterSection(zone.at), true
	case pane.LineZone:
		s.pointLine(zone.Stop)

		return nil, true
	case pane.PillZone:
		return s.clickPill(zone), true
	case pane.StepZone:
		return s.clickStep(zone), true
	case pane.ButtonZone:
		return s.clickButton(zone), true
	case appearance.ThemeRowZone, appearance.ChoiceZone:
		s.listFocus = false

		return s.appearance.Click(tag)
	case logs.RowZone, logs.FilterZone:
		s.listFocus = false
		s.logs.Read()

		return nil, s.logs.Click(tag)
	default:
		return s.appearance.Click(tag)
	}
}

// Context acts on a right click of a theme row in the Appearance section: it moves the focus to
// the theme list and gives the theme's menu, as the section makes it.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the theme's name and the section's entries.
//   - tea.Cmd: nil.
//   - bool: whether the zone is a theme row.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if _, ok := tag.(appearance.ThemeRowZone); !ok {
		return view.ContextMenu{}, nil, false
	}

	s.edit, s.menu, s.listFocus = nil, nil, false

	own, ok := s.appearance.Context(tag)

	return own, nil, ok
}

// CursorZone returns the tag of the theme row under the cursor while the Appearance section's
// theme list shows, whose menu the menu key opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	return s.appearance.CursorZone()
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
	cmd, ok := s.appearance.DoubleClick(tag)
	if ok {
		s.listFocus = false
	}

	return cmd, ok
}

// Scroll handles a step of the wheel over a line of a section's pane or a theme row, as the arrow
// keys do. Over a line, it moves the focus to the section's controls and the cursor up or down.
// Over a theme row, it moves the focus to the theme list and its cursor, and previews the theme
// under it. A step puts back a field being edited and closes the Terminal menu first, as esc does.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the zone is one the view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	s.edit, s.menu = nil, nil

	switch tag.(type) {
	case pane.LineZone:
		if s.section == sectionAppearance {
			return nil, true
		}

		s.listFocus = false

		cmd, _ := s.paneKey(key, s.lines())

		return cmd, true
	case appearance.ThemeRowZone:
		s.listFocus = false
		s.appearance.Scroll(key)

		return nil, true
	case logs.RowZone:
		s.listFocus = false
		s.logs.Scroll(key)

		return nil, true
	default:
		return nil, false
	}
}

// clickButton moves the cursor to the line and presses the button, as enter does with the focus
// on it.
//
// Parameters:
//   - zone: the button.
//
// Returns:
//   - tea.Cmd: the press, or nil.
func (s *State) clickButton(zone pane.ButtonZone) tea.Cmd {
	act, ok := s.pointLine(zone.Stop)
	if !ok || act.Press == nil {
		return nil
	}

	s.button = zone.Button

	return act.Press(zone.Button)
}

// clickPill moves the cursor to the choice and chooses the pill.
//
// Parameters:
//   - zone: the pill.
//
// Returns:
//   - tea.Cmd: the write, or nil when the pill is chosen already.
func (s *State) clickPill(zone pane.PillZone) tea.Cmd {
	act, ok := s.pointLine(zone.Stop)
	if !ok || act.Kind != pane.ActChoice || zone.Pill < 0 || zone.Pill >= len(act.Choices) {
		return nil
	}

	if act.Chosen(s.values) == zone.Pill {
		return nil
	}

	return s.Write(act.Key, act.Choices[zone.Pill])
}

// clickStep moves the cursor to the stepper and steps it, as the arrow keys do.
//
// Parameters:
//   - zone: the arrow.
//
// Returns:
//   - tea.Cmd: the write, or nil at the end of the stepper's range.
func (s *State) clickStep(zone pane.StepZone) tea.Cmd {
	act, ok := s.pointLine(zone.Stop)
	if !ok || act.Kind != pane.ActStepper {
		return nil
	}

	return s.stepBy(act, zone.By)
}

// pointLine moves the focus to the shown section's controls and the cursor to a line a click hit.
//
// Parameters:
//   - stop: the line's place among the lines the cursor stops on.
//
// Returns:
//   - *pane.Act: what the keys do on the line.
//   - bool: false when the section has no such line.
func (s *State) pointLine(stop int) (*pane.Act, bool) {
	lines := s.lines()
	stops := pane.Stops(lines)

	if stop < 0 || stop >= len(stops) {
		return nil, false
	}

	s.listFocus = false
	s.moveTo(stop)

	return lines[stops[stop]].Act, true
}
