// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// FollowMenus makes the terminal report the pointer as an open menu needs it. While a menu of the
// main panel or of a dialog shows, it asks for a report of every move, so the menu can highlight
// the entry under the pointer. Once no menu shows, it goes back to reports of the moves made with
// a button pressed, which is all the rest of the TUI reads. The update loop calls it after each
// message.
//
// Returns:
//   - tea.Cmd: what changes the terminal's reports, or nil while they are as the menus need.
func (m *Mouse) FollowMenus() tea.Cmd {
	wanted := m.on && (m.panel.Cover().MenuOpen() || m.dialogs.MenuOpen(m.size()))
	if wanted == m.hovering {
		return nil
	}

	m.hovering = wanted

	if wanted {
		return tea.Raw(ansi.SetModeMouseAnyEvent)
	}

	// A terminal that keeps one level of mouse reports turns them off as this one ends, so the
	// level the TUI runs at is asked for again.
	return tea.Raw(ansi.ResetModeMouseAnyEvent + ansi.SetModeMouseButtonEvent)
}

// hover hands the zone under the pointer to the open menu, the main panel's or a dialog's. Each
// takes only an entry of its own, so the zones of whatever shows over a menu move no cursor.
//
// Parameters:
//   - at: where the pointer moved to.
func (m *Mouse) hover(at tea.Mouse) {
	if !m.hovering {
		return
	}

	zone, _ := m.zones.At(at.X, at.Y)

	m.panel.MenuHover(zone.Tag)
	m.dialogs.Hover(zone.Tag)
}
