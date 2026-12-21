// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press: enter, esc, and q close the dialog, and every other key waits for it to
// close.
//
// Parameters:
//   - key: the key press.
//   - text: the unused text the key types.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the dialog closed.
func (d *detailsDialog) Key(key, _ string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter, keymap.Esc, keymap.Close:
		return nil, true
	default:
		return nil, false
	}
}

// Paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *detailsDialog) Paste(string) tea.Cmd { return nil }
