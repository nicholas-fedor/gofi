// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Entry is the form of a dialog that asks for one entry, such as Add folder's path.
//
// It holds the field, the status line under it, and Cancel and the action at the right, in that
// focus order. Each control's zone carries the tag the dialog gives it. An Entry holds no lock, so
// only the update loop may use it.
type Entry struct {
	// act does what the dialog asks for, as the action and enter do, and returns its command.
	act func() tea.Cmd
	// Tag returns the tag of a control's zone, by the control's place in the focus order.
	Tag func(control int) any
	// Title is the dialog's title, such as Add folder.
	Title string
	// Label labels the field, such as Folder.
	Label string
	// Action names the button that does what the dialog asks for, such as Add.
	Action string
	// Status is the status line.
	Status Status
	// Input is the field.
	Input Input
	// Focus is the control in focus.
	Focus Focus
}

// Places of an entry's controls in focus order.
const (
	// entryField is the field.
	entryField = iota
	// entryCancel is the Cancel button.
	entryCancel
	// entryAction is the action.
	entryAction
	// entryControls is how many controls take focus.
	entryControls
)

// NewEntry returns an entry with text in its field, which has focus.
//
// Parameters:
//   - title: the dialog's title.
//   - label: the field's label.
//   - action: the button that does what the dialog asks for.
//   - text: the field's text.
//   - tag: returns the tag of a control's zone, by the control's place in the focus order.
//   - act: does what the dialog asks for and returns its command.
//
// Returns:
//   - *Entry: the entry.
func NewEntry(title, label, action, text string, tag func(control int) any, act func() tea.Cmd) *Entry {
	return &Entry{
		act: act, Tag: tag, Status: Status{Text: "", Tone: ToneNone}, Input: NewInput(text), Title: title, Label: label,
		Action: action, Focus: Focus{At: entryField, Count: entryControls},
	}
}

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the action's command, or nil.
//   - bool: whether the click closes the dialog.
func (e *Entry) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= entryControls {
		return nil, false
	}

	e.Focus.At = at

	return e.press()
}

// Draw draws the entry in the middle of area: the field, the status line, and Cancel and the
// action at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (e *Entry) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, e.Title, box.FormWidth, Height(1), pal)
	at := e.Focus.At

	Draw(cv, &rect, []Field{{
		Tag: e.Tag(entryField), Input: &e.Input, Label: e.Label, Focused: at == entryField,
		Width: 0, Beside: false,
	}}, &e.Status, nil, []Button{
		{
			Tag: e.Tag(entryCancel), Label: box.CancelCopy, Kind: ButtonPlain,
			Focused: at == entryCancel,
		},
		{
			Tag: e.Tag(entryAction), Label: e.Action, Kind: ButtonPrimary,
			Focused: at == entryAction,
		},
	}, pal)
}

// Gaps returns the entry's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [Gaps] gives them.
func (e *Entry) Gaps() []int {
	return Gaps(1)
}

// Key handles a key press:
//   - tab, shift+tab and the arrows move the focus.
//   - enter in the field or on the action asks for the action.
//   - enter on Cancel, or esc, closes the dialog.
//   - every other key edits the field while it has focus, and an edit clears the status line.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the action's command, or nil.
//   - bool: whether the key closes the dialog.
func (e *Entry) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return e.press()
	case e.Focus.Move(key):
		return nil, false
	case e.Focus.At == entryField:
		if !e.Input.CursorKey(key) && e.Input.Edit(key, text) {
			e.Status = Status{Text: "", Tone: ToneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// Paste puts pasted text into the field while it has focus, which clears the status line.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (e *Entry) Paste(text string) tea.Cmd {
	if e.Focus.At == entryField {
		e.Input.Insert(text)

		e.Status = Status{Text: "", Tone: ToneNone}
	}

	return nil
}

// press presses the control in focus.
//
// The field and the action do what the dialog asks for. Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the action's command, or nil.
//   - bool: whether the press closes the dialog.
func (e *Entry) press() (tea.Cmd, bool) {
	if e.Focus.At == entryCancel {
		return nil, true
	}

	return e.act(), false
}
