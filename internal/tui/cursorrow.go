// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// actionRow returns the row under the cursor of the part the main panel shows, which the shared
// keys act on: the current item while the Now playing view shows it, a match of the Search view, or
// a row of the open tab.
//
// Returns:
//   - panelview.Row: the row.
//   - bool: whether the cursor is on a row the keys act on.
func (m *Model) actionRow() (panelview.Row, bool) {
	part := m.view.cover.ShownPart()
	if part == nil {
		return panelview.Row{}, false
	}

	return part.Focused()
}

// openAddTo opens the Add to playlist menu for the row under the cursor, as the menu opens on it.
//
// Returns:
//   - tea.Cmd: the listing of the playlists, the toast's timer, or nil while the cursor is on no
//     row.
func (m *Model) openAddTo() tea.Cmd {
	row, ok := m.actionRow()
	if !ok {
		return nil
	}

	return m.view.addTo.Open(&row)
}
