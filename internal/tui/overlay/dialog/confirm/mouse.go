// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import tea "charm.land/bubbletea/v2"

// Click presses the button at a place in the focus order.
//
// Parameters:
//   - at: the button's place.
//
// Returns:
//   - tea.Cmd: the action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	switch at {
	case ActionControl:
		return d.confirm(), true
	case CancelControl:
		return nil, true
	default:
		return nil, false
	}
}
