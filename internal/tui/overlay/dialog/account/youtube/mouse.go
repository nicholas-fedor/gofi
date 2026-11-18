// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

// Click focuses the control at a place in the focus order and presses it when it is a button or a
// row, as enter does.
//
// So a click on a row checks or unchecks it. A click on a field of an unchecked row checks the row,
// and a click on a picker opens its menu. A click on an entry of the open menu chooses it. A click
// elsewhere closes the menu.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - Press: whether the click asks for the add or the save, and whether the dialog closed.
func (f *Form) Click(at int) Press {
	if f.clickMenu(at) {
		return Press{Submit: false, Closed: false}
	}

	switch at {
	case browserControl, profileControl:
		f.check(at)

		f.focus = at
		f.openMenu()

		return Press{Submit: false, Closed: false}
	case clientIDControl, secretControl:
		f.check(at)
	case nameControl:
		// The name is a field, which a click focuses.
	case cookiesControl, googleControl, cancelControl, addControl:
		f.focus = at

		return f.press()
	default:
		return Press{Submit: false, Closed: false}
	}

	f.focus = at

	return Press{Submit: false, Closed: false}
}
