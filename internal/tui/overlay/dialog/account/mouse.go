// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	tea "charm.land/bubbletea/v2"
)

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	if d.ownShows() {
		return d.ownPress(d.own.Click(at))
	}

	if d.options.Showing() {
		if at < 0 || at >= d.focus.Count {
			return nil, false
		}

		d.focus.At = at

		return d.answer(d.options.Press(&d.focus))
	}

	if at < 0 || at >= d.controls() {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Hover puts the cursor of the open menu of the kind's own form on its entry at a place in the
// focus order, such as an entry of the YouTube form's browser menu. Every other place, and a
// dialog without that form, changes nothing.
//
// Parameters:
//   - at: the place in the focus order under the pointer.
func (d *Dialog) Hover(at int) {
	if d.ownShows() {
		d.own.Hover(at)
	}
}

// MenuOpen reports whether a menu of the kind's own form shows, such as the YouTube form's
// browser menu.
//
// Returns:
//   - bool: whether a menu shows.
func (d *Dialog) MenuOpen() bool {
	return d.ownShows() && d.own.MenuOpen()
}
