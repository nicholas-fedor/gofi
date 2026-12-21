// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import tea "charm.land/bubbletea/v2"

// Click presses the control at a place in the focus order, which is Close, which closes the dialog.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the dialog closed.
func (d *detailsDialog) Click(at int) (tea.Cmd, bool) {
	return nil, at == closeControl
}
