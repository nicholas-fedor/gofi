// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"
)

// SectionZone is a section of the section list.
type SectionZone struct {
	// Section is the section.
	Section Section
}

// LineZone is a line of a section's pane the cursor stops on.
type LineZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
}

// PillZone is a pill of a choice in a section's pane.
type PillZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
	// Pill is the pill's place in the choice.
	Pill int
}

// StepZone is an arrow of a stepper in a section's pane.
type StepZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
	// By is -1 for the arrow that lowers the value, or 1 for the one that raises it.
	By int
}

// ButtonZone is a button of a line in a section's pane.
type ButtonZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
	// Button is the button's place on the line.
	Button int
}

// Click handles a click on one of the view's zones: a section opens, as enter does on it in the
// section list, a line takes the cursor, a pill is chosen, an arrow steps its stepper, a button
// is pressed, a theme row is previewed, an appearance is chosen, and Export… exports the theme
// under the cursor. A click puts back a field being edited first, as esc does. A click on the
// Terminal picker opens its menu, or closes it when open, a click on an entry of the open menu
// chooses it, and a click outside the menu closes it.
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
	case SectionZone:
		return s.OpenSection(zone.Section), true
	case LineZone:
		s.pointLine(zone.Stop)

		return nil, true
	case PillZone:
		return s.clickPill(zone), true
	case StepZone:
		return s.clickStep(zone), true
	case ButtonZone:
		return s.clickButton(zone), true
	default:
		return s.clickAppearance(tag)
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

// Scroll handles a step of the wheel over a line of a section's pane, which moves the focus to
// the section's controls and the cursor up or down, or over a theme row, which moves the focus to
// the theme list and its cursor, previewing the theme under it, as the arrow keys do. A step
// puts back a field being edited and closes the Terminal menu first, as esc does.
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
	case LineZone:
		if s.section == SectionAppearance {
			return nil, true
		}

		s.listFocus = false

		cmd, _ := s.paneKey(key, s.lines())

		return cmd, true
	case ThemeRowZone:
		s.focus, s.listFocus = focusThemes, false
		s.themeKey(key)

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
func (s *State) clickButton(zone ButtonZone) tea.Cmd {
	act, ok := s.pointLine(zone.Stop)
	if !ok || act.press == nil {
		return nil
	}

	s.button = zone.Button

	return act.press(zone.Button)
}

// clickPill moves the cursor to the choice and chooses the pill.
//
// Parameters:
//   - zone: the pill.
//
// Returns:
//   - tea.Cmd: the write, or nil when the pill is chosen already.
func (s *State) clickPill(zone PillZone) tea.Cmd {
	act, ok := s.pointLine(zone.Stop)
	if !ok || act.kind != actChoice || zone.Pill < 0 || zone.Pill >= len(act.choices) || s.chosenOf(act) == zone.Pill {
		return nil
	}

	return s.Write(act.key, act.choices[zone.Pill])
}

// clickStep moves the cursor to the stepper and steps it, as the arrow keys do: a number by its
// step, or a choice to the value beside.
//
// Parameters:
//   - zone: the arrow.
//
// Returns:
//   - tea.Cmd: the write, or nil at the end of the stepper's range.
func (s *State) clickStep(zone StepZone) tea.Cmd {
	act, ok := s.pointLine(zone.Stop)

	switch {
	case !ok:
		return nil
	case act.kind == actStepper:
		return s.stepBy(act, zone.By)
	case act.kind == actChoice:
		return s.stepChoice(act, zone.By)
	default:
		return nil
	}
}

// pointLine moves the focus to the shown section's controls and the cursor to a line a click hit.
//
// Parameters:
//   - stop: the line's place among the lines the cursor stops on.
//
// Returns:
//   - *paneAct: what the keys do on the line.
//   - bool: false when the section has no such line.
func (s *State) pointLine(stop int) (*paneAct, bool) {
	lines := s.lines()
	stops := paneStops(lines)

	if stop < 0 || stop >= len(stops) {
		return nil, false
	}

	s.listFocus = false
	s.moveTo(stop)

	return lines[stops[stop]].act, true
}
