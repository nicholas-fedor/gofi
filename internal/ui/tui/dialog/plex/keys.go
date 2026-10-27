// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source/plex"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Key handles a key press: the focus keys, enter on the control in focus, and esc to close.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, unused since the dialog has no field.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Key(key, _ string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		if d.phase == phaseChoosing && d.focus.At < len(d.choices) {
			d.choice = d.focus.At
		}

		return nil, false
	default:
		return nil, false
	}
}

// press presses the control in focus: Copy link copies the link page to the clipboard, Cancel
// closes the dialog, and while the servers show, a server or Add source adds the server chosen.
//
// Returns:
//   - tea.Cmd: the copy or the add, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	if d.phase == phaseChoosing {
		switch {
		case d.focus.At < len(d.choices):
			d.choice = d.focus.At

			return d.add(d.choice), false
		case d.focus.At == len(d.choices):
			return nil, true
		default:
			return d.add(d.choice), false
		}
	}

	switch d.focus.At {
	case copyControl:
		return tea.SetClipboard(plex.LinkPage), false
	case cancelControl:
		return nil, true
	default:
		return nil, false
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
func (d *EditDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		if d.focus.At == editNameControl && !d.name.CursorKey(key) && d.name.Edit(key, text) {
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
func (d *EditDialog) Paste(text string) tea.Cmd {
	if d.focus.At == editNameControl {
		d.name.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// press presses the control in focus: the Name field and Save save the name, Link again closes
// the dialog and asks for the Link Plex dialog of the server, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the save, the command delivering a [signindialog.AgainMsg], or nil.
//   - bool: whether the dialog closed.
func (d *EditDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case editNameControl, editSaveControl:
		return d.save()
	case editLinkControl:
		key := d.source

		return func() tea.Msg { return signindialog.AgainMsg{Key: key} }, true
	case editCancelControl:
		return nil, true
	default:
		return nil, false
	}
}
