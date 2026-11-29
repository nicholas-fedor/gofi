// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// Key handles a key press, as the dialog's [form.Entry] takes it.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the save, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Key(key, text string) (tea.Cmd, bool) {
	return d.answer(d.entry.Key(key, text))
}

// Paste puts pasted text into the field while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *Dialog) Paste(text string) tea.Cmd {
	d.entry.Paste(text)

	return nil
}

// answer does what a key or a click on the entry asks.
//
// The field and the save save the name. Cancel closes the dialog.
//
// Parameters:
//   - asked: what the key or the click asks.
//
// Returns:
//   - tea.Cmd: the save, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) answer(asked form.Press) (tea.Cmd, bool) {
	switch asked {
	case form.PressCancel:
		return nil, true
	case form.PressAction:
		return d.keep(), false
	default:
		return nil, false
	}
}
