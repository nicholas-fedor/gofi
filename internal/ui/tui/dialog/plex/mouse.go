// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import tea "charm.land/bubbletea/v2"

// Click focuses the control at a place in the focus order and presses it, as enter does.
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

	return d.press()
}

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *EditDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= editControls {
		return nil, false
	}

	d.focus.At = at
	if at == editNameControl {
		return nil, false
	}

	return d.press()
}
