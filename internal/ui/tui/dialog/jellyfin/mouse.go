// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import tea "charm.land/bubbletea/v2"

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does. A click on the address focuses it without starting Quick Connect.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.Count {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}
