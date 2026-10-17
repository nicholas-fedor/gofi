// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import tea "charm.land/bubbletea/v2"

// Click focuses the control at a place in the focus order: a choice is picked, and a button is
// pressed, as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog[F]) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= controls {
		return nil, false
	}

	d.focus.At = at

	if at < choices {
		d.choice = at

		return nil, false
	}

	return d.press()
}
