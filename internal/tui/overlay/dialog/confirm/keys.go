// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press:
//   - y takes the action and n cancels, as in the Sources view's remove dialog.
//   - enter presses the button in focus.
//   - tab and the arrows move the focus.
//   - esc closes the dialog.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, unused.
//
// Returns:
//   - tea.Cmd: the action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Key(key, _ string) (tea.Cmd, bool) {
	switch key {
	case keymap.Confirm:
		return d.Click(actionControl)
	case keymap.Cancel, keymap.Esc:
		return nil, true
	case keymap.Enter:
		return d.Click(d.focus.At)
	case keymap.Left, keymap.Right:
		d.focus.Next()

		return nil, false
	default:
		d.focus.Move(key)

		return nil, false
	}
}

// Paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *Dialog) Paste(string) tea.Cmd { return nil }
