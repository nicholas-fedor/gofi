// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the button in focus or moves on from a field, the Password field's enter adds the
// source, and esc closes the dialog, as Cancel does. Every other key edits the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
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
	switch d.focus.At {
	case URLControl:
		return &d.url
	case UserControl:
		return &d.user
	case PasswordControl:
		return &d.password
	default:
		return nil
	}
}

// press presses the control in focus: enter in a field moves to the next control, but the
// Password field's adds the source, as Add source does. Test tests the login, and Cancel
// closes the dialog.
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case URLControl, UserControl:
		d.focus.Next()
	case PasswordControl, AddControl:
		return d.add(), false
	case TestControl:
		return d.test(), false
	case CancelControl:
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}

// Key handles a key press as Add Navidrome / Subsonic does: tab, shift+tab and the up and down
// arrows move the focus, enter presses the button in focus or moves on from a field, the
// Password field's enter saves, and esc closes the dialog, as Cancel does. Every other key
// edits the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the test or the save, or nil.
//   - bool: whether the dialog closed.
func (d *EditDialog) Key(key, text string) (tea.Cmd, bool) {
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
func (d *EditDialog) Paste(text string) tea.Cmd {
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
func (d *EditDialog) field() *form.Input {
	switch d.focus.At {
	case editNameControl:
		return &d.name
	case editURLControl:
		return &d.url
	case editUserControl:
		return &d.user
	case editPasswordControl:
		return &d.password
	default:
		return nil
	}
}

// press presses the control in focus: enter in a field moves to the next control, but the
// Password field's saves, as Save does. Test tests the login, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the test or the save, or nil.
//   - bool: whether the dialog closed.
func (d *EditDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case editNameControl, editURLControl, editUserControl:
		d.focus.Next()
	case editPasswordControl, editSaveControl:
		return d.save(), false
	case editTestControl:
		return d.test(), false
	case editCancelControl:
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}
