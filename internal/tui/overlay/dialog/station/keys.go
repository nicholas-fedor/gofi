// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press as the Add Navidrome / Subsonic dialog does:
//   - the focus keys move the focus.
//   - enter presses the control in focus.
//   - esc closes the dialog.
//
// Enter in the Name field moves on to the Stream URL. Enter in a later field adds or saves the
// station, as its button does.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the call the key starts, or nil.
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
	}

	return nil
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *Dialog) field() *form.Input {
	switch d.focus.At {
	case NameControl:
		return &d.name
	case URLControl:
		return &d.url
	case GenreControl:
		return &d.genre
	case CountryControl:
		return &d.country
	default:
		return nil
	}
}

// press presses the control in focus:
//   - enter in the Name field moves on to the Stream URL.
//   - enter in a later field and the primary button add or save the station.
//   - Cancel closes the dialog.
//   - Remove asks to remove the station.
//
// Returns:
//   - tea.Cmd: the call the control starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	if d.focus.At == NameControl {
		d.focus.Next()

		return nil, false
	}

	if d.field() != nil {
		return d.submit(), false
	}

	switch d.buttons()[d.focus.At-Fields] {
	case confirmButton:
		return d.submit(), false
	case cancelButton:
		return nil, true
	case removeButton:
		station := d.station

		return func() tea.Msg { return RemoveAskMsg{Station: station} }, false
	default:
		return nil, false
	}
}
