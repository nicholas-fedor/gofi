// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// focusOrder returns the panels that take focus in a window, from the left. In the full layout,
// those are the sidebar, the main panel, and the Up next panel where it shows. In every other
// layout, that is the main panel alone.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - []frame.Focus: the panels, in the order tab moves through them.
func focusOrder(width, height int) []frame.Focus {
	switch {
	case layout.For(width, height) != layout.Full:
		return []frame.Focus{frame.FocusMain}
	case layout.ShowsUpNext(width, height):
		return []frame.Focus{frame.FocusSidebar, frame.FocusMain, frame.FocusUpNext}
	default:
		return []frame.Focus{frame.FocusSidebar, frame.FocusMain}
	}
}

// focusKey handles the keys of panel focus in the full layout.
//
// tab and shift+tab move the focus to the next and the previous panel. The sidebar and the Up next
// panel take their list keys while they have focus. The keys they leave go on to the open view and
// the global keys.
//
// An open menu or the remove dialog takes every key instead. The other layouts have no panel to
// move the focus to.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was focus's to handle.
func (m *Model) focusKey(key string) (tea.Cmd, bool) {
	if layout.For(m.width, m.height) != layout.Full || m.panel.Cover().MenuOpen() {
		return nil, false
	}

	if step, ok := focusStep(key); ok {
		m.moveFocus(step)

		return nil, true
	}

	switch m.regions.Focus() {
	case frame.FocusSidebar:
		return m.sidebarKey(key)
	case frame.FocusUpNext:
		return m.upNext.FocusKey(key, m.height, m.state)
	case frame.FocusMain:
		return nil, false
	default:
		return nil, false
	}
}

// focusPanel gives a panel the focus. The sidebar takes its cursor on the open view's row, or on
// Settings while the Settings view shows, and the Up next panel on the current entry, scrolled into
// view.
//
// Parameters:
//   - target: the panel.
func (m *Model) focusPanel(target frame.Focus) {
	m.regions.SetFocus(target)

	switch target {
	case frame.FocusSidebar:
		if m.panel.Cover().Settings() != nil {
			m.side.OpenSettings(m.sidebarRows())
		} else {
			m.side.Open(m.sidebarRows(), int(m.panel.Tabs().Current()))
		}
	case frame.FocusUpNext:
		m.upNext.OpenFocus(m.height, m.state)
	case frame.FocusMain:
		// The main panel keeps its cursor.
	default:
		// No other panel takes focus.
	}
}

// focusPress gives the focus to the panel a press of the mouse hit in the full layout. That is the
// main panel, or the Up next panel with its cursor on the entry pressed.
//
// A press on the sidebar acts on its row and leaves the focus where it is, and the keys then go to
// what the row opened.
//
// A press outside the panels, such as on the header or the player, leaves the focus too. A press
// that closes the help overlay does too. The other layouts have no panel to move the focus to.
//
// Parameters:
//   - col: the column of the press.
//   - row: the row of the press.
//   - hit: the tag of the zone pressed, or nil.
func (m *Model) focusPress(col, row int, hit any) {
	main := layout.MainPanel(m.width, m.height)

	switch {
	case m.help.Open, layout.For(m.width, m.height) != layout.Full:
		return
	case row < main.Row || row >= main.Row+main.Height || col < main.Col:
		return
	case col < main.Col+main.Width:
		m.focusPanel(frame.FocusMain)
	default:
		if m.regions.Focus() != frame.FocusUpNext {
			m.focusPanel(frame.FocusUpNext)
		}

		if zone, ok := hit.(upnext.PanelZone); ok {
			m.upNext.Point(m.state, zone.ID)
		}
	}
}

// moveFocus moves the focus step panels along the panels that take focus in the window, from the
// left, and around from the last panel to the first.
//
// Parameters:
//   - step: 1 for the next panel, or -1 for the previous one.
func (m *Model) moveFocus(step int) {
	order := focusOrder(m.width, m.height)
	at := max(slices.Index(order, m.regions.Focus()), 0)

	m.focusPanel(order[((at+step)%len(order)+len(order))%len(order)])
}

// keepFocus gives the focus back to the main panel when the panel that has it stops showing.
//
// It does the same while the Search view, a menu, a dialog, or a field of the open view takes the
// keys over the main panel. That way the panel that takes the keys is the one in the focus colors.
func (m *Model) keepFocus() {
	over := m.panel.TakesKeys(m.width, m.height) || m.dialogs.Covers()

	if over || !slices.Contains(focusOrder(m.width, m.height), m.regions.Focus()) {
		m.regions.SetFocus(frame.FocusMain)
	}
}

// sidebarKey handles a key press while the sidebar has focus. The list keys move its cursor, and
// enter acts on the row under it as a click on the row does:
//   - it opens a view or Settings.
//   - it opens a built-in list's detail.
//   - it makes a source active.
//   - it opens the add source menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the row starts, or nil.
//   - bool: whether the key was the sidebar's to handle.
func (m *Model) sidebarKey(key string) (tea.Cmd, bool) {
	hit, took := m.side.Key(key, m.sidebarRows())
	if hit == nil {
		return nil, took
	}

	cmd, _ := m.mouse.ZoneClick(hit)

	return cmd, true
}

// sidebarRows returns the rows of the sidebar its cursor stops on.
//
// Returns:
//   - []any: the zones a click on each row hits, from the top.
func (m *Model) sidebarRows() []any {
	side := m.regions.SidebarValues(m.state)

	return side.Targets(m.height)
}

// focusStep returns how far a key moves the focus along the panels.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - int: 1 for tab, and -1 for shift+tab.
//   - bool: false for any other key.
func focusStep(key string) (int, bool) {
	switch key {
	case keymap.NextFocus:
		return 1, true
	case keymap.PrevFocus:
		return -1, true
	default:
		return 0, false
	}
}
