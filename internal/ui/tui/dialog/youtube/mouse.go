// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import tea "charm.land/bubbletea/v2"

// Click focuses the control at a place in the focus order and presses it when it is a button or
// a row, as enter does, so a click on a row checks or unchecks it. A click on a field of an
// unchecked row checks the row, a click on a picker opens its menu, and a click on an entry of
// the open menu chooses it. A click elsewhere closes the menu.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog[S]) Click(at int) (tea.Cmd, bool) {
	if d.showsCode() {
		if at != copyControl && at != codeCancelControl {
			return nil, false
		}

		d.focus = at

		return d.press()
	}

	if d.clickMenu(at) {
		return nil, false
	}

	switch at {
	case browserControl, profileControl:
		d.check(at)

		d.focus = at
		d.openMenu()

		return nil, false
	case clientIDControl, secretControl:
		d.check(at)
	case nameControl:
		// The name is a field, which a click focuses.
	case cookiesControl, googleControl, cancelControl, addControl:
		d.focus = at

		return d.press()
	default:
		return nil, false
	}

	d.focus = at

	return nil, false
}
