// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Rows builds the lines of a section's pane in the grammar of the section boards.
//
// Each row is followed by its hint, when it has one, and then a blank row. A group ends in a rule
// and a blank row.
type Rows struct {
	// lines are the lines so far from the top down.
	lines []Line
}

// Copy the sections share, from their boards.
const (
	// RestartCopy says a change takes effect once gofi starts again.
	RestartCopy = "Applies after a restart."
	// RangeFromCopy starts the range of a number.
	RangeFromCopy = "from "
	// RangeToCopy comes between the ends of a range.
	RangeToCopy = " to "
	// RangeEndCopy ends the line of a range.
	RangeEndCopy = "."
)

// NewRows starts a pane with its title and the blank row below it.
//
// Parameters:
//   - title: the section's title.
//   - button: a button at the right of the title row, or "" for none.
//   - press: what the button does, or nil.
//
// Returns:
//   - *Rows: the pane.
func NewRows(title, button string, press func(int) tea.Cmd) *Rows {
	line := Line{Act: nil, Label: title, Cells: nil, Value: NoValue(), kind: lineTitle}
	if button != "" {
		line.Value = ButtonsValue(button)
		line.Act = PressAct(press)
	}

	return &Rows{lines: []Line{line, blankLine()}}
}

// Add appends a row, its hint when it has one, and the blank row below them.
//
// Parameters:
//   - label: the row's label.
//   - hint: the hint below the row, or "".
//   - value: what the row shows at the right.
//   - act: what the keys do on the row, or nil for a row the cursor skips.
func (p *Rows) Add(label, hint string, value Value, act *Act) {
	p.lines = append(p.lines, Line{Act: act, Label: label, Cells: nil, Value: value, kind: lineRow})

	if hint != "" {
		p.Hint(hint)
	}

	p.Blank()
}

// Blank appends a blank row.
func (p *Rows) Blank() {
	p.lines = append(p.lines, blankLine())
}

// Group ends a group of rows with a rule and the blank row below it.
func (p *Rows) Group() {
	p.Rule()
	p.Blank()
}

// Hint appends a line of text-dim.
//
// Parameters:
//   - text: the line.
func (p *Rows) Hint(text string) {
	p.lines = append(p.lines, Line{Act: nil, Label: text, Cells: nil, Value: NoValue(), kind: lineHint})
}

// Item appends a row of a list.
//
// Parameters:
//   - label: the first column.
//   - cells: the other columns.
//   - value: what the row shows at the right.
//   - act: what the keys do on the row.
func (p *Rows) Item(label string, cells []Cell, value Value, act *Act) {
	p.lines = append(p.lines, Line{Act: act, Label: label, Cells: cells, Value: value, kind: lineItem})
}

// Lines returns the lines built so far from the top down.
//
// Returns:
//   - []Line: the lines.
func (p *Rows) Lines() []Line {
	return p.lines
}

// Path appends a label and its value at the directory column.
//
// Parameters:
//   - label: the label.
//   - value: the value.
func (p *Rows) Path(label, value string) {
	p.lines = append(p.lines, Line{
		Act: nil, Label: label, Cells: nil, Value: TextValue("", theme.Text, value, theme.Text), kind: linePath,
	})
}

// Rule appends a rule across the pane.
func (p *Rows) Rule() {
	p.lines = append(p.lines, Line{Act: nil, Label: "", Cells: nil, Value: NoValue(), kind: lineRule})
}

// Toggle appends the row of a boolean setting with its On and Off pills, that of the setting's
// value shown as chosen.
//
// Parameters:
//   - label: the row's label.
//   - hint: the hint below the row, or "".
//   - key: the setting.
//   - values: the settings.
func (p *Rows) Toggle(label, hint, key string, values settings.Values) {
	act := ChoiceAct(key, settings.TextTrue, settings.TextFalse)
	chosen := 1

	if values.On(key) {
		chosen = 0
	}

	p.Add(label, hint, PillsValue(chosen, onCopy, offCopy), act)
}

// ButtonsValue returns a value of buttons.
//
// Parameters:
//   - labels: the buttons' labels, from left to right.
//
// Returns:
//   - Value: the value.
func ButtonsValue(labels ...string) Value {
	value := NoValue()

	value.Buttons, value.Kind = labels, ValueButtons

	return value
}

// ChoiceAct returns the act of a choice of a setting.
//
// Parameters:
//   - key: the setting.
//   - choices: the setting's values, in the order the pills show them.
//
// Returns:
//   - *Act: the act.
func ChoiceAct(key string, choices ...string) *Act {
	return &Act{Press: nil, Menu: nil, Key: key, Choices: choices, Step: 0, Lo: 0, Hi: 0, Kind: ActChoice}
}

// CursorButtonValue returns one button that shows on the cursor's row alone.
//
// Parameters:
//   - label: the button's label.
//
// Returns:
//   - Value: the value.
func CursorButtonValue(label string) Value {
	value := ButtonsValue(label)

	value.Kind = ValueCursorButton

	return value
}

// FlipAct returns the act of a list row that the arrows and enter flip.
//
// Parameters:
//   - flip: what a flip does.
//
// Returns:
//   - *Act: the act.
func FlipAct(flip func(int) tea.Cmd) *Act {
	return &Act{Press: flip, Menu: nil, Key: "", Choices: nil, Step: 0, Lo: 0, Hi: 0, Kind: ActFlip}
}

// NoValue returns a value that shows nothing.
//
// Returns:
//   - Value: the value.
func NoValue() Value {
	return Value{
		Mark: "", Text: "", Input: nil, Menu: nil, Pills: nil, Buttons: nil, MarkTone: theme.Text,
		Tone: theme.Text, Chosen: 0, Width: 0, Kind: ValueNone,
	}
}

// PillsValue returns the pills of a choice.
//
// Parameters:
//   - chosen: the chosen pill.
//   - labels: the pills' labels, in order.
//
// Returns:
//   - Value: the value.
func PillsValue(chosen int, labels ...string) Value {
	value := NoValue()

	value.Pills, value.Chosen, value.Kind = labels, chosen, ValuePills

	return value
}

// PressAct returns the act of a line that presses its buttons.
//
// Parameters:
//   - press: what a press of a button does.
//
// Returns:
//   - *Act: the act.
func PressAct(press func(int) tea.Cmd) *Act {
	return &Act{Press: press, Menu: nil, Key: "", Choices: nil, Step: 0, Lo: 0, Hi: 0, Kind: ActPress}
}

// StatusValue returns a status with one button after it.
//
// Parameters:
//   - mark: the mark before the status, or "".
//   - markTone: the mark's color.
//   - text: the status.
//   - button: the button's label.
//
// Returns:
//   - Value: the value.
func StatusValue(mark string, markTone theme.Token, text, button string) Value {
	value := TextValue(mark, markTone, text, theme.TextMuted)

	value.Buttons, value.Kind = []string{button}, ValueStatus

	return value
}

// StepAct returns the act of a stepper of a number setting.
//
// Parameters:
//   - key: the setting.
//   - step: how far one press moves it.
//   - lo: the least value.
//   - hi: the greatest value.
//
// Returns:
//   - *Act: the act.
func StepAct(key string, step, lo, hi float64) *Act {
	return &Act{Press: nil, Menu: nil, Key: key, Choices: nil, Step: step, Lo: lo, Hi: hi, Kind: ActStepper}
}

// StepperValue returns a stepper's value.
//
// Parameters:
//   - text: the value as it shows, such as 0.0 dB.
//
// Returns:
//   - Value: the value.
func StepperValue(text string) Value {
	value := NoValue()

	value.Text, value.Kind = text, ValueStepper

	return value
}

// TextValue returns read-only text.
//
// Parameters:
//   - mark: the mark before the text, or "".
//   - markTone: the mark's color.
//   - text: the text.
//   - tone: the text's color.
//
// Returns:
//   - Value: the value.
func TextValue(mark string, markTone theme.Token, text string, tone theme.Token) Value {
	value := NoValue()

	value.Mark, value.MarkTone, value.Text, value.Tone, value.Kind = mark, markTone, text, tone, ValueText

	return value
}

// blankLine returns a blank row.
//
// Returns:
//   - Line: the line.
func blankLine() Line {
	return Line{Act: nil, Label: "", Cells: nil, Value: NoValue(), kind: lineBlank}
}
