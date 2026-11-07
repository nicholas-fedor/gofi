// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press:
//   - tab, shift+tab and the up and down arrows move the focus.
//   - enter in the field or on Link links ListenBrainz.
//   - enter on Cancel and esc close the dialog.
//   - every other key edits the token.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == TokenControl:
		if !d.token.CursorKey(key) && d.token.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// Paste puts pasted text into the token while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *Dialog) Paste(text string) tea.Cmd {
	if d.focus.At == TokenControl {
		d.token.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// press presses the control in focus: the field and Link link ListenBrainz, and Cancel closes
// the dialog.
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	if d.focus.At == CancelControl {
		return nil, true
	}

	return d.link(), false
}
