// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.controls() {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the button in focus or moves on from a field, the last field's enter starts the
// dialog's action, and esc closes the dialog, as Cancel does. Every other key edits the field in
// focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the test or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		field := d.field()
		if field != nil && !field.CursorKey(key) && field.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	}
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *Dialog) Paste(text string) tea.Cmd {
	field := d.field()
	if field != nil {
		field.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *Dialog) field() *form.Input {
	at := d.focus.At

	switch {
	case d.mode == modeEdit && at == 0:
		return &d.name
	case at >= d.offset() && at < d.fields():
		return &d.inputs[at-d.offset()]
	default:
		return nil
	}
}

// press presses the control in focus: enter in a field moves to the next control, but the last
// field's starts the dialog's action, as the action button does. Test tests the login, and
// Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the test or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	at, fields := d.focus.At, d.fields()

	switch {
	case at < fields-1:
		d.focus.Next()
	case at == fields-1, at == d.Control(ActionControl):
		return d.submit(), false
	case at == d.Control(TestControl):
		return d.test(), false
	case at == d.Control(CancelControl):
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}
