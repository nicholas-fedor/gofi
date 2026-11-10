// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// paneRows builds the lines of a section's pane in the grammar of the section boards. Each row is
// followed by its hint, when it has one, and then a blank row. A group ends in a rule and a blank
// row.
type paneRows struct {
	// lines are the lines so far, top down.
	lines []paneLine
}

// newPaneRows starts a pane with its title and the blank row below it.
//
// Parameters:
//   - title: the section's title.
//   - button: a button at the right of the title row, or "" for none.
//   - press: what the button does, or nil.
//
// Returns:
//   - *paneRows: the pane.
func newPaneRows(title, button string, press func(int) tea.Cmd) *paneRows {
	line := paneLine{act: nil, label: title, cells: nil, value: noValue(), kind: paneTitle}
	if button != "" {
		line.value = buttonsValue(button)
		line.act = pressAct(press)
	}

	return &paneRows{lines: []paneLine{line, blankLine()}}
}

// add appends a row, its hint when it has one, and the blank row below them.
//
// Parameters:
//   - label: the row's label.
//   - hint: the hint below the row, or "".
//   - value: what the row shows at the right.
//   - act: what the keys do on the row, or nil for a row the cursor skips.
func (p *paneRows) add(label, hint string, value paneValue, act *paneAct) {
	p.lines = append(p.lines, paneLine{act: act, label: label, cells: nil, value: value, kind: paneRow})

	if hint != "" {
		p.hint(hint)
	}

	p.blank()
}

// blank appends a blank row.
func (p *paneRows) blank() {
	p.lines = append(p.lines, blankLine())
}

// group ends a group of rows: a rule and the blank row below it.
func (p *paneRows) group() {
	p.rule()
	p.blank()
}

// hint appends a line of text-dim.
//
// Parameters:
//   - text: the line.
func (p *paneRows) hint(text string) {
	p.lines = append(p.lines, paneLine{act: nil, label: text, cells: nil, value: noValue(), kind: paneHint})
}

// item appends a row of a list.
//
// Parameters:
//   - label: the first column.
//   - cells: the other columns.
//   - value: what the row shows at the right.
//   - act: what the keys do on the row.
func (p *paneRows) item(label string, cells []paneCell, value paneValue, act *paneAct) {
	p.lines = append(p.lines, paneLine{act: act, label: label, cells: cells, value: value, kind: paneItem})
}

// path appends a label and its value at the directory column.
//
// Parameters:
//   - label: the label.
//   - value: the value.
func (p *paneRows) path(label, value string) {
	p.lines = append(p.lines, paneLine{
		act: nil, label: label, cells: nil, value: textValue("", theme.Text, value, theme.Text), kind: panePath,
	})
}

// rule appends a rule across the pane.
func (p *paneRows) rule() {
	p.lines = append(p.lines, paneLine{act: nil, label: "", cells: nil, value: noValue(), kind: paneRule})
}

// toggle appends the row of a boolean setting with its On and Off pills, the one the setting
// holds chosen.
//
// Parameters:
//   - label: the row's label.
//   - hint: the hint below the row, or "".
//   - key: the setting.
//   - values: the settings.
func (p *paneRows) toggle(label, hint, key string, values settings.Values) {
	act := choiceAct(key, settings.TextTrue, settings.TextFalse)
	chosen := 1

	if values.On(key) {
		chosen = 0
	}

	p.add(label, hint, pillsValue(chosen, onCopy, offCopy), act)
}

// blankLine returns a blank row.
//
// Returns:
//   - paneLine: the line.
func blankLine() paneLine {
	return paneLine{act: nil, label: "", cells: nil, value: noValue(), kind: paneBlank}
}

// buttonsValue returns a value of buttons.
//
// Parameters:
//   - labels: the buttons' labels, from left to right.
//
// Returns:
//   - paneValue: the value.
func buttonsValue(labels ...string) paneValue {
	value := noValue()

	value.buttons, value.kind = labels, valueButtons

	return value
}

// choiceAct returns the act of a choice of a setting.
//
// Parameters:
//   - key: the setting.
//   - choices: the setting's values, in the order the pills show them.
//
// Returns:
//   - *paneAct: the act.
func choiceAct(key string, choices ...string) *paneAct {
	return &paneAct{press: nil, key: key, choices: choices, step: 0, lo: 0, hi: 0, kind: actChoice}
}

// noValue returns a value that shows nothing.
//
// Returns:
//   - paneValue: the value.
func noValue() paneValue {
	return paneValue{
		mark: "", text: "", input: nil, menu: nil, pills: nil, buttons: nil, markTone: theme.Text,
		tone: theme.Text, chosen: 0, width: 0, kind: valueNone,
	}
}

// pillsValue returns the pills of a choice.
//
// Parameters:
//   - chosen: the chosen pill.
//   - labels: the pills' labels, in order.
//
// Returns:
//   - paneValue: the value.
func pillsValue(chosen int, labels ...string) paneValue {
	value := noValue()

	value.pills, value.chosen, value.kind = labels, chosen, valuePills

	return value
}

// pressAct returns the act of a line that presses its buttons.
//
// Parameters:
//   - press: what a press of a button does.
//
// Returns:
//   - *paneAct: the act.
func pressAct(press func(int) tea.Cmd) *paneAct {
	return &paneAct{press: press, key: "", choices: nil, step: 0, lo: 0, hi: 0, kind: actPress}
}

// flipAct returns the act of a list row that the arrows and enter flip.
//
// Parameters:
//   - flip: what a flip does.
//
// Returns:
//   - *paneAct: the act.
func flipAct(flip func(int) tea.Cmd) *paneAct {
	return &paneAct{press: flip, key: "", choices: nil, step: 0, lo: 0, hi: 0, kind: actFlip}
}

// statusValue returns a status with one button after it.
//
// Parameters:
//   - mark: the mark before the status, or "".
//   - markTone: the mark's color.
//   - text: the status.
//   - button: the button's label.
//
// Returns:
//   - paneValue: the value.
func statusValue(mark string, markTone theme.Token, text, button string) paneValue {
	value := textValue(mark, markTone, text, theme.TextMuted)

	value.buttons, value.kind = []string{button}, valueStatus

	return value
}

// stepperValue returns a stepper's value.
//
// Parameters:
//   - text: the value as it shows, such as 0.0 dB.
//
// Returns:
//   - paneValue: the value.
func stepperValue(text string) paneValue {
	value := noValue()

	value.text, value.kind = text, valueStepper

	return value
}

// textValue returns read-only text.
//
// Parameters:
//   - mark: the mark before the text, or "".
//   - markTone: the mark's color.
//   - text: the text.
//   - tone: the text's color.
//
// Returns:
//   - paneValue: the value.
func textValue(mark string, markTone theme.Token, text string, tone theme.Token) paneValue {
	value := noValue()

	value.mark, value.markTone, value.text, value.tone, value.kind = mark, markTone, text, tone, valueText

	return value
}
