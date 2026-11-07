// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// actionRow returns the row under the cursor of the part the main panel shows, which the shared
// keys act on: the current item while the Now playing view shows it, a match of the Search view, or
// a row of the open tab.
//
// Returns:
//   - panel.Row: the row.
//   - bool: whether the cursor is on a row the keys act on.
func (m *Model) actionRow() (panel.Row, bool) {
	part := m.view.shownPart()
	if part == nil {
		return panel.Row{}, false
	}

	return part.Focused()
}
