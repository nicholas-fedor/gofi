// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import tea "charm.land/bubbletea/v2"

// Click focuses the control at a place in the focus order and presses it when it is a button.
// A click on a station, counted from Controls, puts the cursor on it and checks or
// unchecks it.
//
// Parameters:
//   - at: the control's place in the focus order, or Controls and up for a station.
//
// Returns:
//   - tea.Cmd: the call the button starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	switch {
	case at >= Controls && at-Controls < len(d.entries):
		d.focus.At = ListControl
		d.pos.Point(at-Controls, listRows, len(d.entries))
		d.toggle()

		return nil, false
	case at == FileControl || at == ListControl:
		d.focus.At = at

		return nil, false
	case at == CancelControl || at == ImportControl:
		d.focus.At = at

		return d.press()
	default:
		return nil, false
	}
}
