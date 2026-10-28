// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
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
	if d.choices != nil {
		if at < 0 || at >= d.focus.Count {
			return nil, false
		}

		d.focus.At = at

		return d.choosePress()
	}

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
// dialog's action or the shown method's wait on a code, and esc closes the dialog, as Cancel does.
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
	if d.choices != nil {
		return d.chooseKey(key)
	}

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
	fields := d.shown().Fields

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
		return d.input(d.shown().Fields[at-d.offset()].Name)
	default:
		return nil
	}
}

// press presses the control in focus: enter in a field moves to the next control, but the last
// field's starts the dialog's action, as the action button does, the shown method's wait on a
// code, or the rename of the edit of a kind that relinks. A button presses as [pressButton] says.
//
// Returns:
//   - tea.Cmd: the test, the start or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	at, fields, code := d.focus.At, d.fields(), d.shown().Code != nil

	switch {
	case at < fields-1:
		d.focus.Next()
	case at == fields-1 && d.renames():
		return d.rename()
	case at == fields-1 && code:
		return d.start(), false
	case at == fields-1:
		return d.submit(), false
	default:
		return d.pressButton(at - fields)
	}

	return nil, false
}

// pressButton presses a button: the button at the left as [pressLeft] says, Cancel closes the
// dialog, and the action renames the source in the edit of a kind that relinks, saves an edit of
// a method that waits on a code, or submits.
//
// Parameters:
//   - button: the button's place after the fields.
//
// Returns:
//   - tea.Cmd: the command the button starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressButton(button int) (tea.Cmd, bool) {
	switch {
	case button == leftButton:
		return d.pressLeft()
	case button == cancelButton:
		return nil, true
	case button == actionButton && d.renames():
		return d.rename()
	case button == actionButton && d.shown().Code != nil:
		return d.save(), false
	case button == actionButton:
		return d.submit(), false
	default:
		// Every button is listed above.
	}

	return nil, false
}

// pressLeft presses the button at the left: Link again hands the source over to the dialog that
// signs in to it again, Copy link copies the page a code is entered on, the switch opens the next
// method, and Test tests the login.
//
// Returns:
//   - tea.Cmd: the hand-over, the copy or the test, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressLeft() (tea.Cmd, bool) {
	switch d.leftName() {
	case RelinkControl:
		key := d.key

		return func() tea.Msg { return signindialog.AgainMsg{Key: key} }, true
	case CopyControl:
		return tea.SetClipboard(d.shown().Code.Link), false
	case SwitchControl:
		d.switchMethod()

		return nil, false
	default:
		return d.test(), false
	}
}

// switchMethod opens the kind's next method: the wait for a code stops, the secrets the new
// method does not ask for are wiped, and the focus goes to the first field the new method adds,
// or to its first field.
func (d *Dialog) switchMethod() {
	d.stopWait()

	before := d.shown().Fields

	d.gen++

	d.busy, d.method = false, (d.method+1)%len(d.kind.Methods)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	after := d.shown().Fields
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
