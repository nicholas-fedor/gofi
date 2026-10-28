// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"slices"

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
// dialog's action or the open method's wait on a code, and esc closes the dialog, as Cancel does.
// Every other key edits the field in focus, and an address that changes stops the wait for its
// code.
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
			d.edited()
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
		d.edited()
	}

	return nil
}

// edited takes in a change of the field in focus: a changed address of a kind that waits on a
// code stops the wait for it, and any change clears the status line.
func (d *Dialog) edited() {
	at := d.focus.At - d.offset()
	fields := d.open().Fields

	if d.waits() && at >= 0 && at < len(fields) && fields[at].Address {
		d.stopWait()

		d.gen++
	}

	d.status = form.Status{Text: "", Tone: form.ToneNone}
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
		return d.input(d.open().Fields[at-d.offset()].Name)
	default:
		return nil
	}
}

// press presses the control in focus: enter in a field moves to the next control, but the last
// field's starts the dialog's action, as the action button does, or the open method's wait on a
// code. Test tests the login, the switch opens the next method, Cancel closes the dialog, and a
// method that waits on a code saves an edit with its Save.
//
// Returns:
//   - tea.Cmd: the test, the start or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	at, fields, code := d.focus.At, d.fields(), d.open().Code != nil

	switch {
	case at < fields-1:
		d.focus.Next()
	case at == fields-1 && code:
		return d.start(), false
	case at == fields-1:
		return d.submit(), false
	default:
		return d.pressButton(at - fields)
	}

	return nil, false
}

// pressButton presses a button: Test tests the login, the switch opens the next method, Cancel
// closes the dialog, and the action submits, or saves an edit of a method that waits on a code.
//
// Parameters:
//   - button: the button's place after the fields.
//
// Returns:
//   - tea.Cmd: the test or the action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressButton(button int) (tea.Cmd, bool) {
	switch {
	case button == leftButton && d.open().Switch != "":
		d.switchMethod()
	case button == leftButton:
		return d.test(), false
	case button == cancelButton:
		return nil, true
	case button == actionButton && d.open().Code != nil:
		return d.save(), false
	case button == actionButton:
		return d.submit(), false
	default:
		// Every button is listed above.
	}

	return nil, false
}

// switchMethod opens the kind's next method: the wait for a code stops, the secrets the new
// method does not ask for are wiped, and the focus goes to the first field the new method adds,
// or to its first field.
func (d *Dialog) switchMethod() {
	d.stopWait()

	before := d.open().Fields

	d.gen++

	d.busy, d.method = false, (d.method+1)%len(d.kind.Methods)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	after := d.open().Fields
	focus := 0

	for i, field := range after {
		if !slices.ContainsFunc(before, func(was Field) bool { return was.Name == field.Name }) {
			focus = i

			break
		}
	}

	for i, field := range d.kind.fields() {
		if field.Secret && !slices.ContainsFunc(after, func(now Field) bool { return now.Name == field.Name }) {
			d.inputs[i].Wipe()
		}
	}

	d.focus = form.Focus{At: d.offset() + focus, Count: d.controls()}
}

// waits reports whether any method of the kind waits on a code.
//
// Returns:
//   - bool: whether one does.
func (d *Dialog) waits() bool {
	return slices.ContainsFunc(d.kind.Methods, func(method Method) bool { return method.Code != nil })
}
