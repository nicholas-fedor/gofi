// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// change changes the line under the cursor by one place. A choice moves to the pill beside the
// chosen one, and a stepper moves by its step. A press line's focus moves to the button beside, and
// a flip line flips.
//
// Parameters:
//   - lines: the section's lines.
//   - stops: the lines the cursor stops on.
//   - by: -1 for left, or 1 for right.
//
// Returns:
//   - tea.Cmd: the write or the flip, or nil when nothing changed.
func (s *State) change(lines []pane.Line, stops []int, by int) tea.Cmd {
	act, ok := pane.CursorAct(lines, stops, s.stop())
	if !ok {
		return nil
	}

	switch act.Kind {
	case pane.ActChoice:
		return s.stepChoice(act, by)
	case pane.ActStepper:
		return s.stepBy(act, by)
	case pane.ActPress:
		buttons := len(lines[stops[s.stop()]].Value.Buttons)

		s.button = max(min(s.button+by, buttons-1), 0)

		return nil
	case pane.ActFlip:
		return act.Press(0)
	case pane.ActEdit, pane.ActMenu:
		return nil
	default:
		return nil
	}
}

// lines returns the lines of the shown section's pane, and keeps the section's cursor on one of the
// lines it stops on.
//
// Returns:
//   - []pane.Line: the lines, or nil for the Appearance section, which draws its own.
func (s *State) lines() []pane.Line {
	var lines []pane.Line

	switch s.section {
	case sectionPlayback:
		lines = s.playback.Lines(sectionNames()[sectionPlayback])
	case sectionLibrary:
		lines = s.library.Lines(sectionNames()[sectionLibrary])
	case sectionSources:
		lines = s.sources.Lines(sectionNames()[sectionSources])
	case sectionScrobbling:
		lines = s.scrobbling.Lines(sectionNames()[sectionScrobbling])
	case sectionDesktop:
		lines = s.desktop.Lines(sectionNames()[sectionDesktop])
	case sectionAdvanced:
		lines = s.advanced.Lines(sectionNames()[sectionAdvanced])
	case sectionAppearance, sectionLog, sectionCount:
		return nil
	default:
		return nil
	}

	at := s.sectionIndex()

	s.stops[at] = max(min(s.stops[at], len(pane.Stops(lines))-1), 0)

	return lines
}

// sectionIndex returns the shown section's place in the list.
//
// Returns:
//   - int: the place.
func (s *State) sectionIndex() int {
	return max(min(int(s.section), int(sectionCount)-1), 0)
}

// moveTo moves the cursor to a line it stops on, with the focus on the line's first button.
//
// Parameters:
//   - stop: the line's place among the lines the cursor stops on.
func (s *State) moveTo(stop int) {
	if stop != s.stop() {
		s.button = 0
	}

	s.stops[s.sectionIndex()] = stop
}

// paneKey handles a key press while a section's controls have focus.
//
// The list keys move the cursor between the lines it stops on. Left and right change a choice or a
// number, or move between the buttons. Enter takes the next choice or presses, and esc goes back to
// the section list. Every other key is left to the caller.
//
// Parameters:
//   - key: the key press.
//   - lines: the section's lines.
//
// Returns:
//   - tea.Cmd: the write or the press, or nil.
//   - bool: whether the view used the key.
func (s *State) paneKey(key string, lines []pane.Line) (tea.Cmd, bool) {
	stops := pane.Stops(lines)

	switch key {
	case keymap.Esc:
		s.listFocus = true

		return nil, true
	case keymap.Left, keymap.ListLeft:
		return s.change(lines, stops, -1), true
	case keymap.Right, keymap.ListRight:
		return s.change(lines, stops, 1), true
	case keymap.Enter:
		return s.press(lines, stops), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.moveTo(paging.Moved(s.stop(), len(stops), max(len(stops)/layout.Halves, 1), key))

		return nil, true
	}
}

// press acts on the line under the cursor. A choice takes its next pill, from the last back to the
// first. A press line presses the button in focus, and a flip line flips.
//
// Parameters:
//   - lines: the section's lines.
//   - stops: the lines the cursor stops on.
//
// Returns:
//   - tea.Cmd: the write or the press, or nil.
func (s *State) press(lines []pane.Line, stops []int) tea.Cmd {
	act, ok := pane.CursorAct(lines, stops, s.stop())
	if !ok {
		return nil
	}

	switch act.Kind {
	case pane.ActChoice:
		return s.Write(act.Key, act.Choices[(act.Chosen(s.values)+1)%len(act.Choices)])
	case pane.ActPress, pane.ActFlip:
		return act.Press(s.button)
	case pane.ActEdit:
		s.startEdit(act.Key)

		return nil
	case pane.ActMenu:
		s.openMenu(act)

		return nil
	case pane.ActStepper:
		return nil
	default:
		return nil
	}
}

// stepChoice moves a choice to the pill beside the chosen one.
//
// Parameters:
//   - act: the choice.
//   - by: -1 for the value before, or 1 for the one after.
//
// Returns:
//   - tea.Cmd: the write, or nil when the choice is at the end of its values already.
func (s *State) stepChoice(act *pane.Act, by int) tea.Cmd {
	at := act.Chosen(s.values)
	next := max(min(at+by, len(act.Choices)-1), 0)

	if next == at {
		return nil
	}

	return s.Write(act.Key, act.Choices[next])
}

// stepBy steps a stepper's setting by one step, within its range.
//
// Parameters:
//   - act: the stepper.
//   - by: -1 to lower it, or 1 to raise it.
//
// Returns:
//   - tea.Cmd: the write, or nil when the setting is at the end of its range already.
func (s *State) stepBy(act *pane.Act, by int) tea.Cmd {
	now := s.values.Number(act.Key)
	next := max(min(now+float64(by)*act.Step, act.Hi), act.Lo)

	if next == now {
		return nil
	}

	return s.Write(act.Key, strconv.FormatFloat(next, 'f', -1, 64))
}

// stop returns the cursor's place among the lines of the shown section it stops on.
//
// Returns:
//   - int: the place.
func (s *State) stop() int {
	return s.stops[s.sectionIndex()]
}
