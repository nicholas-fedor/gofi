// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the control in focus, esc closes the dialog, as Cancel does, and every other key edits
// the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog[S]) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		if field := d.field(); field != nil && !field.CursorKey(key) && field.Edit(key, text) {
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
func (d *Dialog[S]) Paste(text string) tea.Cmd {
	if field := d.field(); field != nil {
		field.Insert(text)
		d.edited()
	}

	return nil
}

// edited clears a failure once a field changes, and leaves a call in flight or the wait's
// status as it is.
func (d *Dialog[S]) edited() {
	if d.status.Tone == form.ToneFailed {
		d.status = d.restingStatus()
	}
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *Dialog[S]) field() *form.Input {
	switch {
	case d.phase == phaseAuthorize && d.focus.At == addressControl:
		return &d.address
	case d.phase == phaseAuthorize:
		return nil
	case d.focus.At == idControl:
		return &d.id
	case d.focus.At == secretControl:
		return &d.secret
	default:
		return nil
	}
}

// press presses the control in focus. In the form, enter on the client ID moves on, and the
// client secret and Add source start the sign-in. While it waits, enter on the address pastes it,
// and Copy link copies the link to SoundCloud's sign-in page to the clipboard. Cancel closes the
// dialog.
//
// Returns:
//   - tea.Cmd: the start, the paste or the copy, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog[S]) press() (tea.Cmd, bool) {
	if d.phase == phaseAuthorize {
		switch d.focus.At {
		case addressControl:
			return d.pasteAddress(), false
		case copyControl:
			if d.link == nil {
				return nil, false
			}

			return tea.SetClipboard(d.link.URL()), false
		default:
			return nil, true
		}
	}

	switch d.focus.At {
	case idControl:
		d.focus.Next()

		return nil, false
	case cancelControl:
		return nil, true
	default:
		return d.start(), false
	}
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the control in focus, the Name field's enter saves, and esc closes the dialog, as
// Cancel does. Every other key edits the name while it has focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *RenameDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		if d.focus.At == renameNameControl && !d.name.CursorKey(key) && d.name.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	}
}

// Paste puts pasted text into the name while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *RenameDialog) Paste(text string) tea.Cmd {
	if d.focus.At == renameNameControl {
		d.name.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// press presses the control in focus: the Name field and Save save the name, and Cancel closes
// the dialog.
//
// Returns:
//   - tea.Cmd: the save, or nil.
//   - bool: whether the dialog closed.
func (d *RenameDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case renameNameControl, renameSaveControl:
		return d.save()
	case renameCancelControl:
		return nil, true
	default:
		return nil, false
	}
}
