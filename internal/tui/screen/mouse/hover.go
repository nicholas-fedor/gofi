// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// Hovered returns the cells of the row, tab or button the pointer is over, which the frame lifts.
//
// A zone lifts only while ui.mouse is on, once the pointer has moved over the window since the
// terminal last had focus. No menu may be open, since an open menu's cursor follows the pointer. A
// zone under an open dialog lifts only when it is one of the dialog's own controls.
//
// Parameters:
//   - zones: the zones of the frame being drawn.
//
// Returns:
//   - layout.Rect: the cells of the zone.
//   - bool: whether a zone lifts.
func (m *Mouse) Hovered(zones canvas.Zones) (layout.Rect, bool) {
	none := layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}

	if !m.on || !m.pointed || m.menuOpen() {
		return none, false
	}

	zone, ok := zones.At(m.ptr.col, m.ptr.row)
	if !ok || !zone.Hover {
		return none, false
	}

	width, height := m.size()
	if m.dialogs.Holds(width, height) && !m.dialogs.Takes(zone.Tag) {
		return none, false
	}

	return zone.Cells, true
}

// noteFocus forgets the pointer's cell once the terminal loses focus, so no zone lifts until the
// pointer moves over the window again.
//
// Parameters:
//   - msg: the message, which may be a focus report.
func (m *Mouse) noteFocus(msg tea.Msg) {
	if _, ok := msg.(tea.BlurMsg); ok {
		m.pointed = false
	}
}

// hover hands the zone under the pointer to the open menu, the main panel's or a dialog's. Each
// takes only an entry of its own, so the zones of whatever shows over a menu move no cursor.
//
// Parameters:
//   - at: where the pointer moved to.
func (m *Mouse) hover(at tea.Mouse) {
	zone, _ := m.zones.At(at.X, at.Y)

	m.panel.MenuHover(zone.Tag)
	m.dialogs.Hover(zone.Tag)
}

// menuOpen reports whether a menu of the main panel or of a dialog is open.
//
// Returns:
//   - bool: whether a menu is open.
func (m *Mouse) menuOpen() bool {
	return m.panel.Cover().MenuOpen() || m.dialogs.MenuOpen(m.size())
}

// sameZone reports whether two cells are in the same zone of the frame on screen, or both in none.
//
// Parameters:
//   - from: the first cell.
//   - to: the second cell.
//
// Returns:
//   - bool: whether the cells share a zone.
func (m *Mouse) sameZone(from, to tea.Mouse) bool {
	before, wasIn := m.zones.At(from.X, from.Y)
	after, isIn := m.zones.At(to.X, to.Y)

	return wasIn == isIn && before.Cells == after.Cells
}
