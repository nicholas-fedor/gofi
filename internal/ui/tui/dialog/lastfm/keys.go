// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Key handles a key press:
//   - the focus keys move the focus.
//   - enter presses the control in focus.
//   - esc closes the dialog.
//   - every other key edits the field in focus while the form shows.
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
		if field := d.field(); field != nil && !field.CursorKey(key) && field.Edit(key, text) {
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
	if field := d.field(); field != nil {
		field.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus or the form does not show.
func (d *Dialog) field() *form.Input {
	if d.phase != formPhase {
		return nil
	}

	switch d.focus.At {
	case keyControl:
		return &d.apiKey
	case secretControl:
		return &d.secret
	default:
		return nil
	}
}

// press presses the control in focus. In the form, enter on the API key moves on. The shared
// secret and Continue start the sign-in. While it waits, Copy link copies the page where the user
// allows gofi to the clipboard. Cancel and Done close the dialog.
//
// Returns:
//   - tea.Cmd: the start or the copy, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	switch d.phase {
	case formPhase:
		switch d.focus.At {
		case keyControl:
			d.focus.Next()

			return nil, false
		case cancelControl:
			return nil, true
		default:
			return d.start(), false
		}
	case waitingPhase:
		if d.focus.At == copyControl && d.link != nil {
			return tea.SetClipboard(d.link.Page().Reveal()), false
		}

		return nil, d.focus.At == waitCancelControl
	case donePhase:
		return nil, true
	default:
		return nil, false
	}
}
