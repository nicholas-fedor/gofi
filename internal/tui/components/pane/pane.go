// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// lineKind is what one line of a section's pane holds.
type lineKind int

// ValueKind is how a line shows its value at the right of the pane.
type ValueKind int

// ActKind is what the keys do on the line under the cursor.
type ActKind int

// Action names what a section asks of the caller, beyond a change of a setting.
type Action int

// Line is one line of a section's pane, top down.
//
// Each line takes one row of the pane.
type Line struct {
	// Act is what the keys do while the cursor is on the line, or nil for a line the cursor
	// skips.
	Act *Act
	// Label is the row's label at the left, the hint's text, or a list row's first column.
	Label string
	// Cells are a list row's other columns.
	Cells []Cell
	// Value is what the line shows at the right.
	Value Value
	// kind is the kind of line.
	kind lineKind
}

// Value is what a line shows at the right of the pane.
type Value struct {
	// Mark comes before Text, such as a status's ✓, or is "".
	Mark string
	// Text is the read-only text, the stepper's value, or the status before a button.
	Text string
	// MarkTone colors the mark.
	MarkTone theme.Token
	// Tone colors the text.
	Tone theme.Token
	// Input is the field being edited, for a field, or nil.
	Input *form.Input
	// Menu is a picker's open menu, or nil.
	Menu *PickerMenu
	// Pills are the choice's labels, in order.
	Pills []string
	// Buttons are the buttons' labels, from left to right.
	Buttons []string
	// Chosen is the pill that is chosen.
	Chosen int
	// Width is a picker's fill width.
	Width int
	// Kind is how the value shows.
	Kind ValueKind
}

// Cell is one column of a list row, after its first.
type Cell struct {
	// Text is the column's text.
	Text string
	// Tone colors the text.
	Tone theme.Token
	// At is where the column starts, from the pane's first column.
	At int
}

// Act is what the keys do on a line under the cursor.
//
// A choice or a stepper changes a setting. A press acts on one of the line's buttons, and a
// picker opens a menu.
type Act struct {
	// Press acts on the button at a place on the line, or is nil.
	Press func(button int) tea.Cmd
	// Menu returns a picker's menu as it opens, or is nil.
	Menu func() *PickerMenu
	// Key is the setting a choice, a stepper, a field or a picker changes, or "".
	Key string
	// Choices are the setting's values, in the order the pills show them.
	Choices []string
	// Step is how far one press of a stepper moves the setting.
	Step float64
	// Lo is the least value of a stepper's setting.
	Lo float64
	// Hi is the greatest value of a stepper's setting.
	Hi float64
	// Kind is what the keys do.
	Kind ActKind
}

// ActionMsg asks the caller to do what a section's button or row stands for.
type ActionMsg struct {
	// Act is the action.
	Act Action
}

// Host is the Settings view as a section reads and writes through it.
//
// It holds the settings the sections show and writes their changes. It also holds the open picker
// menu and the field being edited.
//
//nolint:iface // Host is a shared contract. The Settings view implements it and its sections consume it.
type Host interface {
	// Values returns the settings the sections show, by key.
	Values() settings.Values
	// Write changes a setting at once and stores it, one write at a time per setting.
	Write(key string, args ...string) tea.Cmd
	// MenuOf returns the open menu when it is the one of a setting's picker, or nil.
	MenuOf(key string) *PickerMenu
	// FieldValue returns the field of a text setting, with the field being edited when it is
	// the setting's.
	FieldValue(key string) Value
	// Editing reports whether a text setting is edited in its field.
	Editing(key string) bool
	// EditWith edits a text setting in its field, with text in place of the setting's own.
	EditWith(key, text string)
}

// The kinds of line in a pane.
const (
	// lineBlank is a blank row.
	lineBlank lineKind = iota + 1
	// lineTitle is the section's title, with a button at the right or not.
	lineTitle
	// lineRow is a label at the left and its value at the right.
	lineRow
	// lineHint is a line of text-dim below a row.
	lineHint
	// lineRule is a rule across the pane.
	lineRule
	// lineItem is a row of a list, with columns at fixed places.
	lineItem
	// linePath is a label and a value at a fixed column, such as a directory.
	linePath
)

// How a line shows its value.
const (
	// ValueNone shows nothing.
	ValueNone ValueKind = iota
	// ValueText shows read-only text.
	ValueText
	// ValuePills shows the pills of a choice, the chosen one on the accent.
	ValuePills
	// ValueStepper shows the value between the arrows that change it.
	ValueStepper
	// ValueButtons shows buttons.
	ValueButtons
	// ValueStatus shows a status and one button after it.
	ValueStatus
	// ValueCursorButton shows one button on the cursor's row alone, as a list row's Remove.
	ValueCursorButton
	// ValueField shows the field of a text setting.
	ValueField
	// ValuePicker shows a picker, which opens a menu.
	ValuePicker
)

// What the keys do on a line.
const (
	// ActChoice moves between the pills with the arrows, and enter takes the next one.
	ActChoice ActKind = iota + 1
	// ActStepper steps the setting with the arrows.
	ActStepper
	// ActPress moves between the buttons with the arrows, and enter presses the one in focus.
	ActPress
	// ActFlip flips the line with the arrows and enter alike, as a list row's in search does.
	ActFlip
	// ActEdit starts editing a text setting in its field with enter.
	ActEdit
	// ActMenu opens the line's picker menu with enter.
	ActMenu
)

// What a section asks of the caller.
const (
	// ActionOpenSources opens the Sources view.
	ActionOpenSources Action = iota + 1
	// ActionRescan scans the music folders.
	ActionRescan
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

// Chosen returns the pill of the choice that is the setting's value.
//
// Parameters:
//   - values: the settings.
//
// Returns:
//   - int: the pill, or 0 when the setting's value is none of the choices.
func (a *Act) Chosen(values settings.Values) int {
	text := values.Text(a.Key)

	for i, choice := range a.Choices {
		if choice == text {
			return i
		}
	}

	return 0
}

// CursorAct returns what the keys do on the line under the cursor.
//
// Parameters:
//   - lines: the section's lines.
//   - stops: the lines the cursor stops on.
//   - stop: the cursor's place among them.
//
// Returns:
//   - *Act: what the keys do.
//   - bool: false when the cursor stops on no line.
func CursorAct(lines []Line, stops []int, stop int) (*Act, bool) {
	if stop < 0 || stop >= len(stops) {
		return nil, false
	}

	return lines[stops[stop]].Act, true
}

// Stops returns the lines the cursor stops on, top down.
//
// Parameters:
//   - lines: the section's lines.
//
// Returns:
//   - []int: the lines' places among lines.
func Stops(lines []Line) []int {
	stops := make([]int, 0, len(lines))

	for i := range lines {
		if lines[i].Act != nil {
			stops = append(stops, i)
		}
	}

	return stops
}
