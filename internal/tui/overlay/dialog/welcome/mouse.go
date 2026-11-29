// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"
)

// Click focuses the control at a place in the focus order. It presses the control when it is not
// a folder, as enter does. The controls mark [dialog.BeneathZone] zones, since another dialog can
// show over this one and take its own controls' clicks.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *firstRun) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= len(d.controls()) {
		return nil, false
	}

	d.focus.At = at
	if d.folder() != nil {
		return nil, false
	}

	return d.press()
}
