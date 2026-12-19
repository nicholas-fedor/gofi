// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// restMsg ends a wait for the pointer to rest.
type restMsg struct {
	// seq numbers the wait, which only the latest one ends.
	seq int
}

// restWait is how long the pointer keeps to its place before the cut text under it unfolds.
const restWait = 500 * time.Millisecond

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
	zone, ok := m.pointedAt(zones)
	if !ok || !zone.Hover {
		return layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, false
	}

	return zone.Cells, true
}

// Unfolded returns the cut text the pointer rests on, which the frame shows in full. The pointer
// rests once it has kept to its place for 0.5 s, and a key, a paste, a click or the wheel ends the
// rest. A cut text unfolds only where a zone could lift, as [Mouse.Hovered] says.
//
// Parameters:
//   - zones: the zones of the frame being drawn.
//   - cuts: the cut texts of the frame being drawn.
//
// Returns:
//   - canvas.Cut: the cut text.
//   - bool: whether a cut text unfolds.
func (m *Mouse) Unfolded(zones canvas.Zones, cuts canvas.Cuts) (canvas.Cut, bool) {
	if _, ok := m.pointedAt(zones); !ok || !m.resting {
		return canvas.Cut{Full: "", Cells: layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, Style: canvas.Style{}},
			false
	}

	return cuts.At(m.ptr.col, m.ptr.row)
}

// other takes the messages besides the mouse's that the pointer follows:
//   - the end of a rest of the pointer, which unfolds the cut text under it.
//   - a key or a paste, which ends a rest.
//   - the terminal losing focus, which forgets the pointer's cell, so nothing lifts until the
//     pointer moves over the window again.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was the end of a rest, which no other part takes.
func (m *Mouse) other(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case restMsg:
		m.resting = msg.seq == m.rests

		return true
	case tea.KeyPressMsg, tea.PasteMsg:
		m.resting = false
	case tea.BlurMsg:
		m.pointed, m.resting = false, false
	default:
		// Every other message leaves the pointer as it is.
	}

	return false
}

// pointedAt returns the zone under the pointer, and whether what is under the pointer shows. It
// shows while ui.mouse is on, once the pointer has moved over the window since the terminal last
// had focus. No menu may be open, since an open menu's cursor follows the pointer. Under an open
// dialog, only the dialog's own controls show.
//
// Parameters:
//   - zones: the zones of the frame being drawn.
//
// Returns:
//   - canvas.Zone: the zone under the pointer, or the zero zone for none.
//   - bool: whether what is under the pointer shows.
func (m *Mouse) pointedAt(zones canvas.Zones) (canvas.Zone, bool) {
	zone, _ := zones.At(m.ptr.col, m.ptr.row)

	if !m.on || !m.pointed || m.menuOpen() {
		return zone, false
	}

	width, height := m.size()

	return zone, !m.dialogs.Holds(width, height) || m.dialogs.Takes(zone.Tag)
}

// rest ends any rest under way and, where the pointer moved onto a cut text, starts a new wait
// for it to rest there.
//
// Parameters:
//   - at: where the pointer moved to.
//
// Returns:
//   - tea.Cmd: the timer that ends the wait after 0.5 s, or nil where no cut text is.
func (m *Mouse) rest(at tea.Mouse) tea.Cmd {
	m.rests++

	m.resting = false

	if _, ok := m.cuts.At(at.X, at.Y); !ok {
		return nil
	}

	seq := m.rests

	return tea.Tick(restWait, func(time.Time) tea.Msg { return restMsg{seq: seq} })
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

// sameZone reports whether two cells are in the same zone and the same cut text of the frame on
// screen, or both in none.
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
	cutBefore, wasCut := m.cuts.At(from.X, from.Y)
	cutAfter, isCut := m.cuts.At(to.X, to.Y)

	return wasIn == isIn && before.Cells == after.Cells && wasCut == isCut && cutBefore.Cells == cutAfter.Cells
}
