// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Key handles a key press:
//   - esc and Cancel close the dialog.
//   - enter in the field reads the file at once.
//   - enter on Keep original or Import & apply keeps the theme.
//   - the focus keys move the focus.
//   - every other key edits the path, which is read after a pause.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *importTheme) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == fileControl && !d.file.CursorKey(key) && d.file.Edit(key, text):
		return d.edited(), false
	default:
		return nil, false
	}
}

// Paste puts pasted text into the field when it has focus, which is read after a pause.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the pause, or nil.
func (d *importTheme) Paste(text string) tea.Cmd {
	if d.focus.At != fileControl {
		return nil
	}

	d.file.Insert(text)

	return d.edited()
}

// press presses the control in focus:
//   - the field reads the file.
//   - Cancel closes the dialog.
//   - Keep original and Import & apply keep the theme, or ask for the file before one is read.
//
// Returns:
//   - tea.Cmd: the read or the keep, or nil.
//   - bool: whether the dialog closed.
func (d *importTheme) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case fileControl:
		return d.read(), false
	case cancelControl:
		return nil, true
	case originalControl, importControl:
		if d.imported == nil {
			if d.status.Tone == form.ToneNone {
				d.status = form.Status{Text: status.MissingCopy + "file", Tone: form.ToneFailed}
			}

			return nil, false
		}

		if d.focus.At == originalControl {
			return d.keep(d.imported.Original), false
		}

		return d.keep(d.imported.Adjusted), false
	default:
		return nil, false
	}
}
