// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import tea "charm.land/bubbletea/v2"

// Click presses Cancel or Remove.
//
// Parameters:
//   - at: [RemoveCancelControl] or [RemoveConfirmControl].
//
// Returns:
//   - tea.Cmd: the removal, or nil.
//   - bool: whether the dialog closed, which a press of either button closes.
func (d *RemoveDialog) Click(at int) (tea.Cmd, bool) {
	switch at {
	case RemoveConfirmControl:
		return d.remove(), true
	case RemoveCancelControl:
		return nil, true
	default:
		return nil, false
	}
}
