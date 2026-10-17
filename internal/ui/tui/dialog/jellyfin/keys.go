// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Key handles a key press: the focus keys, enter on the control in focus, and esc to close.
// Enter in the address starts Quick Connect, and in the password mode moves on from a field,
// with the Password field's enter logging in. An address that changes stops the wait for its
// code. Every other key edits the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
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
			d.edited(field)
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
		d.edited(field)
	}

	return nil
}

// edited takes in a change of a field: a changed address stops the wait for its code, and any
// change clears the status line.
//
// Parameters:
//   - field: the field that changed.
func (d *Dialog) edited(field *form.Input) {
	if field == &d.url {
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
	switch {
	case d.at() == nameControl:
		return &d.name
	case d.at() == urlControl:
		return &d.url
	case d.withPassword && d.at() == userControl:
		return &d.user
	case d.withPassword && d.at() == passwordControl:
		return &d.password
	default:
		return nil
	}
}

// press presses the control in focus: enter in the name moves on, enter in the address starts
// Quick Connect, Use password switches to the password mode, Cancel closes the dialog, and an
// edit's Save saves it.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	if d.withPassword {
		return d.pressPassword()
	}

	switch d.at() {
	case nameControl:
		d.focus.Next()
	case urlControl:
		return d.start(), false
	case usePasswordControl:
		d.switchMode()
	case quickCancelControl:
		return nil, true
	case quickSaveControl:
		return d.save(), false
	default:
		// Every control is listed above.
	}

	return nil, false
}

// pressPassword presses the control in focus in the password mode: enter in the address or the
// user moves on, enter in the password or on the add logs in, Quick Connect goes back to the
// code, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the login, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressPassword() (tea.Cmd, bool) {
	switch d.at() {
	case nameControl, urlControl, userControl:
		d.focus.Next()
	case passwordControl, addControl:
		return d.login(), false
	case quickConnectControl:
		d.switchMode()
	case cancelControl:
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}

// switchMode switches between the Quick Connect and password modes, stopping the wait for a
// code and putting the focus on the first control the new mode adds.
func (d *Dialog) switchMode() {
	d.stopWait()

	d.gen++

	d.busy, d.withPassword = false, !d.withPassword
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	if d.withPassword {
		d.focus = d.ring(userControl)

		return
	}

	d.password.Wipe()

	d.focus = d.ring(urlControl)
}
