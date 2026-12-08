// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press. Esc closes the dialog, and enter presses the control in focus. In the
// File field the keys edit the path, and enter reads the playlist. On the stations:
//   - the list keys move the cursor.
//   - space checks or unchecks the station under it.
//   - a checks them all.
//   - enter imports the checked ones.
//
// Tab and shift+tab move between the controls.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the call the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *importDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.At == listControl:
		d.listKey(key)

		return nil, false
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == fileControl:
		if !d.path.CursorKey(key) && d.path.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// Paste puts pasted text into the File field while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *importDialog) Paste(text string) tea.Cmd {
	if d.focus.At == fileControl {
		d.path.Insert(text)
	}

	return nil
}

// Scroll moves the cursor among the stations a step, wherever the focus is.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil.
func (d *importDialog) Scroll(key string) tea.Cmd {
	d.step(key)

	return nil
}

// listKey handles a key press while the stations have focus:
//   - the list keys move the cursor.
//   - space checks or unchecks the station under it.
//   - a checks them all or unchecks them all.
//   - tab and shift+tab move the focus on.
//
// Parameters:
//   - key: the key press.
func (d *importDialog) listKey(key string) {
	switch {
	case key == keymap.Toggle:
		d.toggle()
	case key == keymap.ToggleAll:
		d.toggleAll()
	case key == keymap.NextFocus || key == keymap.PrevFocus:
		d.focus.Move(key)
	case paging.Moves(key):
		d.step(key)
	default:
		// Other keys do nothing on the stations.
	}
}

// step moves the cursor among the stations for a list key, and scrolls the list to keep it in
// view.
//
// Parameters:
//   - key: the list key, such as down or page down.
func (d *importDialog) step(key string) {
	d.pos.Cursor = paging.Moved(d.pos.Cursor, len(d.entries), listRows, key)
	d.pos.Offset = paging.Scrolled(d.pos.Offset, d.pos.Cursor, listRows, len(d.entries))
}

// press presses the control in focus. The File field reads the playlist. The stations list and the
// Import button each import the checked stations. Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the call the control starts, or nil.
//   - bool: whether the dialog closed.
func (d *importDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case fileControl:
		return d.readCmd(), false
	case listControl, importControl:
		return d.importCmd(), false
	case cancelControl:
		return nil, true
	default:
		return nil, false
	}
}
