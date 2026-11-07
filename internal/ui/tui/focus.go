// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// panelFocus is the panel of the full layout that has focus. It draws its border in the focus
// color and takes the list keys.
type panelFocus int

// Panels that take focus. The main panel is the zero panelFocus, and the only panel with focus in
// the compact layout.
const (
	// focusMain is the main panel, which shows the open view.
	focusMain panelFocus = iota
	// focusSidebar is the sidebar, whose cursor opens a view or picks a source.
	focusSidebar
	// focusUpNext is the Up next panel of wide windows, whose cursor jumps to an entry or removes
	// it.
	focusUpNext
)

// sidebarEnds is how many rows the sidebar's cursor stops on after the sources: the add source
// row and Settings.
const sidebarEnds = 2

// focusOrder returns the panels that take focus in a window, from the left: the sidebar, the
// main panel and the Up next panel where it shows in the full layout, and the main panel alone
// in every other layout.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - []panelFocus: the panels, in the order tab moves through them.
func focusOrder(width, height int) []panelFocus {
	switch {
	case layout.For(width, height) != layout.Full:
		return []panelFocus{focusMain}
	case layout.ShowsUpNext(width, height):
		return []panelFocus{focusSidebar, focusMain, focusUpNext}
	default:
		return []panelFocus{focusSidebar, focusMain}
	}
}

// focusKey handles the keys of panel focus in the full layout. tab and shift+tab move the focus to
// the next and the previous panel. The sidebar and the Up next panel take their list keys while
// they have focus. The keys they leave go on to the open view and the global keys. An open menu or
// the remove dialog takes every key instead. The other layouts have no panel to move the focus to.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was focus's to handle.
func (m *Model) focusKey(key string) (tea.Cmd, bool) {
	if layout.For(m.width, m.height) != layout.Full || m.view.menuOpen() {
		return nil, false
	}

	if step, ok := focusStep(key); ok {
		m.moveFocus(step)

		return nil, true
	}

	switch m.view.focus {
	case focusSidebar:
		return m.sidebarKey(key)
	case focusUpNext:
		return m.upNextPanelKey(key)
	case focusMain:
		return nil, false
	default:
		return nil, false
	}
}

// moveFocus moves the focus step panels along the panels that take focus in the window, from the
// left, and around from the last panel to the first. The sidebar takes its cursor on the open
// view's row, and the Up next panel on the current entry, scrolled into view.
//
// Parameters:
//   - step: 1 for the next panel, or -1 for the previous one.
func (m *Model) moveFocus(step int) {
	order := focusOrder(m.width, m.height)
	at := max(slices.Index(order, m.view.focus), 0)

	m.view.focus = order[((at+step)%len(order)+len(order))%len(order)]

	switch m.view.focus {
	case focusSidebar:
		m.view.sidebar = openRow(&m.view, m.sidebarRows())
	case focusUpNext:
		m.view.nextList.Open()
		m.revealNext()
	case focusMain:
		// The main panel keeps its cursor.
	default:
		// No other panel takes focus.
	}
}

// keepFocus gives the focus back to the main panel when the panel that has it stops showing. It
// does the same while the Search view, a menu, a dialog or a field of the open view takes the keys
// over the main panel. That
// way the panel that takes the keys is the one in the focus colors.
func (m *Model) keepFocus() {
	vw := &m.view
	over := vw.search.Showing() || vw.menuOpen() || vw.dialog != nil || vw.welcome != nil ||
		vw.typingPart(layout.For(m.width, m.height)) != nil

	if over || !slices.Contains(focusOrder(m.width, m.height), vw.focus) {
		vw.focus = focusMain
	}
}

// sidebarKey handles a key press while the sidebar has focus. The list keys move its cursor. enter
// acts on the row under it as a click on the row does:
//   - it opens a view or Settings.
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
	targets := m.sidebarRows()

	switch {
	case key == keymap.Enter:
		cmd, _ := m.zoneClick(targets[min(m.view.sidebar, len(targets)-1)])

		return cmd, true
	case paging.Moves(key):
		m.view.sidebar = paging.Moved(m.view.sidebar, len(targets), len(targets), key)

		return nil, true
	default:
		return nil, false
	}
}

// upNextPanelKey handles a key press while the Up next panel has focus, as the Queue view does.
// enter plays the entry under the cursor, and x removes it. The list keys move the cursor, and the
// panel scrolls to show it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
//   - bool: whether the key was the panel's to handle.
func (m *Model) upNextPanelKey(key string) (tea.Cmd, bool) {
	m.view.nextList.Fit(upNextRows(m.height))

	cmd, ok := m.view.nextList.Key(key, "")
	if ok {
		m.revealNext()
	}

	return cmd, ok
}

// sidebarRows returns the rows of the sidebar its cursor stops on, as the window's height fits
// them.
//
// Returns:
//   - []any: the zones a click on each row hits, from the top.
func (m *Model) sidebarRows() []any {
	return sidebarTargets(&m.view, sidebarRoom(panelHeight(m.height)-style.BorderCells))
}

// revealNext scrolls the Up next panel so the entry under its cursor shows.
func (m *Model) revealNext() {
	m.view.upNext.Reveal(&m.state, upNextRows(m.height), m.view.nextList.Position(&m.state))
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

// sidebarTargets returns the rows of the sidebar its cursor stops on, from the top, as the zones
// a click on each row hits: the views and the SOURCES header, the sources and the add source row
// as far as room reaches, and Settings.
//
// Parameters:
//   - vw: the TUI state, which lists the sources.
//   - room: how many rows the sources and the add source row may take.
//
// Returns:
//   - []any: the rows' zones.
func sidebarTargets(vw *view, room int) []any {
	views := tabs()
	shown := min(len(vw.lineup), max(room, 0))
	targets := make([]any, 0, len(views)+shown+sidebarEnds)

	for _, each := range views {
		targets = append(targets, chrome.TabZone{Number: int(each)})
	}

	for i := range shown {
		targets = append(targets, chrome.SourceZone{Index: i})
	}

	if room > shown {
		targets = append(targets, chrome.AddSourceZone{})
	}

	return append(targets, chrome.SettingsZone{})
}

// sidebarRoom returns how many rows of the sidebar the sources and the add source row may take:
// its rows inside the border less the views, the gap above the SOURCES header and Settings.
//
// Parameters:
//   - inside: the sidebar's height inside its border.
//
// Returns:
//   - int: the rows.
func sidebarRoom(inside int) int {
	return inside - len(tabs()) - sourcesGap - 1
}

// openRow returns where the sidebar's cursor starts: on the row of the view that shows, Settings
// while the Settings view does, or else the open view.
//
// Parameters:
//   - vw: the TUI state.
//   - targets: the rows the cursor stops on.
//
// Returns:
//   - int: the row's position in targets.
func openRow(vw *view, targets []any) int {
	if vw.settings != nil {
		return max(slices.Index(targets, any(chrome.SettingsZone{})), 0)
	}

	return max(slices.Index(targets, any(chrome.TabZone{Number: int(vw.tab)})), 0)
}

// sidebarCursor returns the zone of the row under the sidebar's cursor while the sidebar has
// focus.
//
// Parameters:
//   - vw: the TUI state.
//   - room: how many rows the sources and the add source row may take.
//
// Returns:
//   - any: the zone's tag, or nil while the sidebar has no focus.
func sidebarCursor(vw *view, room int) any {
	if vw.focus != focusSidebar {
		return nil
	}

	targets := sidebarTargets(vw, room)

	return targets[max(min(vw.sidebar, len(targets)-1), 0)]
}

// upNextRows returns how many entries the Up next panel shows: its rows inside the border.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the rows.
func upNextRows(height int) int {
	return panelHeight(height) - style.BorderCells
}
