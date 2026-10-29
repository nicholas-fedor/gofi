// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"
)

// Zone is a control of the Welcome dialog. A click focuses it and presses it when it is not a
// folder. It is a zone of its own rather than a [dialog.ControlZone], since a flow dialog can
// show over the Welcome dialog and take its own controls' clicks.
type Zone struct {
	// Index is the control's place in the dialog's focus order.
	Index int
}

// Click focuses the control at a place in the focus order. It presses the control when it is not
// a folder, as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - Action: what the press asks of the caller.
func (d *Dialog) Click(at int) (tea.Cmd, Action) {
	if at < 0 || at >= len(d.controls()) {
		return nil, Stays
	}

	d.focus.At = at
	if d.folder() != nil {
		return nil, Stays
	}

	return d.press()
}
