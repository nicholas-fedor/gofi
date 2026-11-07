// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import tea "charm.land/bubbletea/v2"

// Click focuses the control at a place in the focus order. It presses the control when it is a
// button, as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the call the button starts, or nil.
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
