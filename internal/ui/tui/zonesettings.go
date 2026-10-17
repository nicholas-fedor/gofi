// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// settingsSectionZone is a section of the Settings view's section list.
type settingsSectionZone struct {
	// section is the section.
	section settingsSection
}

// settingsLineZone is a line of a section's pane the cursor stops on.
type settingsLineZone struct {
	// stop is the line's place among the lines the cursor stops on.
	stop int
}

// settingsPillZone is a pill of a choice in a section's pane.
type settingsPillZone struct {
	// stop is the line's place among the lines the cursor stops on.
	stop int
	// pill is the pill's place in the choice.
	pill int
}

// settingsStepZone is an arrow of a stepper in a section's pane.
type settingsStepZone struct {
	// stop is the line's place among the lines the cursor stops on.
	stop int
	// by is -1 for the arrow that lowers the value, or 1 for the one that raises it.
	by int
}

// settingsButtonZone is a button of a line in a section's pane.
type settingsButtonZone struct {
	// stop is the line's place among the lines the cursor stops on.
	stop int
	// button is the button's place on the line.
	button int
}

// The Settings view's sections, lines, pills, arrows and buttons take clicks, and its lines
// take the wheel.
var (
	_ clicker  = settingsSectionZone{section: 0}
	_ clicker  = settingsLineZone{stop: 0}
	_ scroller = settingsLineZone{stop: 0}
	_ clicker  = settingsPillZone{stop: 0, pill: 0}
	_ clicker  = settingsStepZone{stop: 0, by: 0}
	_ clicker  = settingsButtonZone{stop: 0, button: 0}
)

// click opens the section, as enter does on it in the section list.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (z settingsSectionZone) click(model *Model) tea.Cmd {
	if model.view.settings == nil {
		return nil
	}

	return model.view.settings.openSection(z.section)
}

// click moves the focus to the section's controls and the cursor to the line.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z settingsLineZone) click(model *Model) tea.Cmd {
	if state := model.view.settings; state != nil {
		state.pointLine(z.stop)
	}

	return nil
}

// scroll moves the focus to the section's controls and the cursor up or down, as the arrow keys
// do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (settingsLineZone) scroll(model *Model, key string) tea.Cmd {
	state := model.view.settings
	if state == nil || state.section == sectionAppearance {
		return nil
	}

	state.listFocus = false

	cmd, _ := state.paneKey(key, state.lines())

	return cmd
}

// click moves the cursor to the choice and chooses the pill.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the write, or nil when the pill is chosen already.
func (z settingsPillZone) click(model *Model) tea.Cmd {
	state := model.view.settings
	if state == nil {
		return nil
	}

	act, ok := state.pointLine(z.stop)
	if !ok || act.kind != actChoice || z.pill < 0 || z.pill >= len(act.choices) || state.chosenOf(act) == z.pill {
		return nil
	}

	return state.write(act.key, act.choices[z.pill])
}

// click moves the cursor to the stepper and steps it, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the write, or nil at the end of the stepper's range.
func (z settingsStepZone) click(model *Model) tea.Cmd {
	state := model.view.settings
	if state == nil {
		return nil
	}

	act, ok := state.pointLine(z.stop)
	if !ok || act.kind != actStepper {
		return nil
	}

	return state.stepBy(act, z.by)
}

// click moves the cursor to the line and presses the button, as enter does with the focus on
// it.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the press, or nil.
func (z settingsButtonZone) click(model *Model) tea.Cmd {
	state := model.view.settings
	if state == nil {
		return nil
	}

	act, ok := state.pointLine(z.stop)
	if !ok || act.press == nil {
		return nil
	}

	state.button = z.button

	return act.press(z.button)
}

// pointLine moves the focus to the shown section's controls and the cursor to a line a click hit.
//
// Parameters:
//   - stop: the line's place among the lines the cursor stops on.
//
// Returns:
//   - *paneAct: what the keys do on the line.
//   - bool: false when the section has no such line.
func (s *settingsState) pointLine(stop int) (*paneAct, bool) {
	lines := s.lines()
	stops := paneStops(lines)

	if stop < 0 || stop >= len(stops) {
		return nil, false
	}

	s.listFocus = false
	s.moveTo(stop)

	return lines[stops[stop]].act, true
}
