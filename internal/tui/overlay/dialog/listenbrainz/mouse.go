// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import tea "charm.land/bubbletea/v2"

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= Controls {
		return nil, false
	}

	d.focus.At = at
	if at == TokenControl {
		return nil, false
	}

	return d.press()
}
