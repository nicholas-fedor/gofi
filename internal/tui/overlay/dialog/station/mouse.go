// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import tea "charm.land/bubbletea/v2"

// Click presses Cancel or Remove.
//
// Parameters:
//   - at: 0 for Cancel or 1 for Remove.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
//   - bool: whether the dialog closed, which a press of either button closes.
func (d *removeDialog) Click(at int) (tea.Cmd, bool) {
	switch at {
	case removeConfirmControl:
		return d.remove(), true
	case removeCancelControl:
		return nil, true
	default:
		return nil, false
	}
}
