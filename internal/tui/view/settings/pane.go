// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// paneKind is what one line of a section's pane holds.
type paneKind int

// valueKind is how a line shows its value at the right of the pane.
type valueKind int

// actKind is what the keys do on the line under the cursor.
type actKind int

// paneLine is one line of a section's pane, top down. Each line takes one row of the pane.
type paneLine struct {
	// act is what the keys do while the cursor is on the line, or nil for a line the cursor
	// skips.
	act *paneAct
	// label is the row's label at the left, the hint's text, or a list row's first column.
	label string
	// cells are a list row's other columns.
	cells []paneCell
	// value is what the line shows at the right.
	value paneValue
	// kind is what the line holds.
	kind paneKind
}

// paneValue is what a line shows at the right of the pane.
type paneValue struct {
	// mark comes before text, such as a status's ✓, or is "".
	mark string
	// text is the read-only text, the stepper's value, or the status before a button.
	text string
	// markTone colors the mark.
	markTone theme.Token
	// tone colors the text.
	tone theme.Token
	// input is the field being edited, for a field, or nil.
	input *form.Input
	// menu is a picker's open menu, or nil.
	menu *pickerMenu
	// pills are the choice's labels, in order.
	pills []string
	// buttons are the buttons' labels, from left to right.
	buttons []string
	// chosen is the pill that is chosen.
	chosen int
	// width is a picker's fill width.
	width int
	// kind is how the value shows.
	kind valueKind
}

// paneCell is one column of a list row, after its first.
type paneCell struct {
	// text is the column's text.
	text string
	// tone colors the text.
	tone theme.Token
	// at is where the column starts, from the pane's first column.
	at int
}

// paneAct is what the keys do on a line under the cursor: a choice or a stepper changes the
// setting key, and a press runs press.
type paneAct struct {
	// press acts on the line's button with the given place, or is nil.
	press func(button int) tea.Cmd
	// key is the setting a choice or a stepper changes, or "".
	key string
	// choices are the setting's values, in the order the pills show them.
	choices []string
	// step is how far one press of a stepper moves the setting.
	step float64
	// lo is the least value of a stepper's setting.
	lo float64
	// hi is the greatest value of a stepper's setting.
	hi float64
	// kind is what the keys do.
	kind actKind
}

// What the lines of a pane hold.
const (
	// paneBlank is a blank row.
	paneBlank paneKind = iota + 1
	// paneTitle is the section's title, with a button at the right or not.
	paneTitle
	// paneRow is a label at the left and its value at the right.
	paneRow
	// paneHint is a line of text-dim below a row.
	paneHint
	// paneRule is a rule across the pane.
	paneRule
	// paneItem is a row of a list, with columns at fixed places.
	paneItem
	// panePath is a label and a value at a fixed column, such as a directory.
	panePath
)

// How a line shows its value.
const (
	// valueNone shows nothing.
	valueNone valueKind = iota
	// valueText shows read-only text.
	valueText
	// valuePills shows the pills of a choice, the chosen one on the accent.
	valuePills
	// valueStepper shows the value between the arrows that change it.
	valueStepper
	// valueButtons shows buttons.
	valueButtons
	// valueStatus shows a status and one button after it.
	valueStatus
	// valueCursorButton shows one button on the cursor's row alone, as a list row's Remove.
	valueCursorButton
	// valueField shows the field of a text setting.
	valueField
	// valuePicker shows a picker, which opens a menu.
	valuePicker
)

// What the keys do on a line.
const (
	// actChoice moves between the pills with the arrows, and enter takes the next one.
	actChoice actKind = iota + 1
	// actStepper steps the setting with the arrows.
	actStepper
	// actPress moves between the buttons with the arrows, and enter presses the one in focus.
	actPress
	// actFlip flips the line with the arrows and enter alike, as a list row's in search does.
	actFlip
	// actEdit starts editing a text setting in its field with enter.
	actEdit
	// actMenu opens the line's picker menu with enter.
	actMenu
)

// Pane layout, from the 120x36 settings section boards.
const (
	// itemInset is where a list row's first column starts in the pane.
	itemInset = 3
	// pathInset is where a directory's value starts in the pane.
	pathInset = 12
	// paneButtonGap is the blank cells between two buttons, and between a status and its
	// button.
	paneButtonGap = 2
)

// Labels of the On and Off pills, and the values they stand for.
const (
	// onCopy is the pill of a boolean setting that is on.
	onCopy = "On"
	// offCopy is the pill of a boolean setting that is off.
	offCopy = "Off"
)

// change changes the line under the cursor by one place. A choice moves to the pill beside the
// chosen one, and a stepper moves by its step. A press line's focus moves to the button beside,
// and a flip line flips.
//
// Parameters:
//   - lines: the section's lines.
//   - stops: the lines the cursor stops on.
//   - by: -1 for left, or 1 for right.
//
// Returns:
//   - tea.Cmd: the write or the flip, or nil when nothing changed.
func (s *State) change(lines []paneLine, stops []int, by int) tea.Cmd {
	act, ok := cursorAct(lines, stops, s.stop())
	if !ok {
		return nil
	}

	switch act.kind {
	case actChoice:
		return s.stepChoice(act, by)
	case actStepper:
		return s.stepBy(act, by)
	case actPress:
		buttons := len(lines[stops[s.stop()]].value.buttons)

		s.button = max(min(s.button+by, buttons-1), 0)

		return nil
	case actFlip:
		return act.press(0)
	case actEdit, actMenu:
		return nil
	default:
		return nil
	}
}

// chosenOf returns the pill of a choice the setting holds.
//
// Parameters:
//   - act: the choice.
//
// Returns:
//   - int: the pill, or 0 when the setting holds none of the choices.
func (s *State) chosenOf(act *paneAct) int {
	text := s.values.text(act.key)

	for i, choice := range act.choices {
		if choice == text {
			return i
		}
	}

	return 0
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

// paneKey handles a key press while a section's controls have focus. The list keys move the
// cursor between the lines it stops on. Left and right change a choice or a number, or move
// between the buttons. Enter takes the next choice or presses, and esc goes back to the section
// list. Every other key is left to the caller.
//
// Parameters:
//   - key: the key press.
//   - lines: the section's lines.
//
// Returns:
//   - tea.Cmd: the write or the press, or nil.
//   - bool: whether the view used the key.
func (s *State) paneKey(key string, lines []paneLine) (tea.Cmd, bool) {
	stops := paneStops(lines)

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

// press acts on the line under the cursor. A choice takes its next pill, from the last back to
// the first. A press line presses the button in focus, and a flip line flips.
//
// Parameters:
//   - lines: the section's lines.
//   - stops: the lines the cursor stops on.
//
// Returns:
//   - tea.Cmd: the write or the press, or nil.
func (s *State) press(lines []paneLine, stops []int) tea.Cmd {
	act, ok := cursorAct(lines, stops, s.stop())
	if !ok {
		return nil
	}

	switch act.kind {
	case actChoice:
		return s.write(act.key, act.choices[(s.chosenOf(act)+1)%len(act.choices)])
	case actPress, actFlip:
		return act.press(s.button)
	case actEdit:
		s.startEdit(act.key)

		return nil
	case actMenu:
		s.openMenu(act.key)

		return nil
	case actStepper:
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
func (s *State) stepChoice(act *paneAct, by int) tea.Cmd {
	at := s.chosenOf(act)
	next := max(min(at+by, len(act.choices)-1), 0)

	if next == at {
		return nil
	}

	return s.write(act.key, act.choices[next])
}

// stepBy steps a stepper's setting by one step, within its range.
//
// Parameters:
//   - act: the stepper.
//   - by: -1 to lower it, or 1 to raise it.
//
// Returns:
//   - tea.Cmd: the write, or nil when the setting is at the end of its range already.
func (s *State) stepBy(act *paneAct, by int) tea.Cmd {
	now := s.values.number(act.key)
	next := max(min(now+float64(by)*act.step, act.hi), act.lo)

	if next == now {
		return nil
	}

	return s.write(act.key, strconv.FormatFloat(next, 'f', -1, 64))
}

// stop returns the cursor's place among the lines of the shown section it stops on.
//
// Returns:
//   - int: the place.
func (s *State) stop() int {
	return s.stops[s.sectionIndex()]
}

// cursorAct returns what the keys do on the line under the cursor.
//
// Parameters:
//   - lines: the section's lines.
//   - stops: the lines the cursor stops on.
//   - stop: the cursor's place among them.
//
// Returns:
//   - *paneAct: what the keys do.
//   - bool: false when the cursor stops on no line.
func cursorAct(lines []paneLine, stops []int, stop int) (*paneAct, bool) {
	if stop < 0 || stop >= len(stops) {
		return nil, false
	}

	return lines[stops[stop]].act, true
}

// paneStops returns the lines the cursor stops on, top down.
//
// Parameters:
//   - lines: the section's lines.
//
// Returns:
//   - []int: the lines' places among lines.
func paneStops(lines []paneLine) []int {
	stops := make([]int, 0, len(lines))

	for i := range lines {
		if lines[i].act != nil {
			stops = append(stops, i)
		}
	}

	return stops
}
