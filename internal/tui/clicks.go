// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/header"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/tabstrip"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// zoneClick does what a click on a zone of the chrome or of the Add to playlist menu does.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Model) zoneClick(tag any) (tea.Cmd, bool) {
	if cmd, ok := m.frameClick(tag); ok {
		return cmd, true
	}

	return m.playerClick(tag)
}

// frameClick does what a click on the header, the tab strip or the sidebar does:
//   - a view's row or tab opens the view, as its number key does.
//   - a source lists it on the Playlists view or as the active source.
//   - Add source opens the add source menu over the Sources view.
//   - Settings opens the Settings view, or closes it while it shows.
//   - the search box opens the Search view with the input in focus.
//   - the help hint opens the help overlay, and a click anywhere on it closes it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Model) frameClick(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case tabstrip.Zone:
		return m.goTo(panelview.TabNumber(zone.Number)), true
	case sidebar.ViewZone:
		return m.goTo(panelview.TabNumber(zone.Number)), true
	case sidebar.SourceZone:
		return m.pickSource(zone.Index), true
	case sidebar.AddSourceZone:
		return m.openAddMenu(), true
	case sidebar.SettingsZone:
		return m.toggleSettings(), true
	case header.BoxZone:
		m.focusSearch()

		return nil, true
	case header.HelpZone:
		m.view.help.Open = true

		return nil, true
	case help.CloseZone:
		m.view.help.Open = false

		return nil, true
	default:
		return nil, false
	}
}

// playerClick does what a click on a player, a toast or the Add to playlist menu does:
//   - a control does what its playback key does, wherever the focus is.
//   - the volume mutes, or restores the volume from before the mute, as m does.
//   - the info block opens the Now playing view, or closes it while it shows.
//   - the next track opens the Queue view.
//   - a row of the mini player's up next list takes the cursor.
//   - a toast is dismissed.
//   - an entry of the menu is chosen, as enter does with the cursor on it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Model) playerClick(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case transport.ControlZone:
		return m.key(zone.Key), true
	case transport.VolumeZone:
		return m.keys.Mute(&m.state), true
	case player.NowViewZone:
		m.toggleNowPlaying()

		return nil, true
	case player.QueueViewZone:
		return m.goTo(panelview.TabQueue), true
	case upnext.RowZone:
		m.view.upNext.SetCursor(zone.Index)

		return nil, true
	case chrome.ToastZone:
		m.view.toasts.Dismiss(zone.Index)

		return nil, true
	case menuItemZone:
		if !m.view.addTo.Showing() {
			return nil, true
		}

		return m.view.addTo.Pick(zone.index), true
	default:
		return nil, false
	}
}

// zoneOpen does what the second click of a double-click on a zone of the chrome does, after the
// first selected it: an entry of the mini player's up next list or of the Up next panel plays, as
// enter does on it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the jump command, or nil.
//   - bool: whether the zone is one of them.
func (m *Model) zoneOpen(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case upnext.RowZone:
		m.view.upNext.SetCursor(zone.Index)

		return m.view.upNext.MiniKey(keymap.Enter, &m.state), true
	case upnext.PanelZone:
		return m.view.upNext.JumpTo(zone.ID), true
	default:
		return nil, false
	}
}

// zoneScroll does what a step of the wheel over a zone of the chrome or of the Add to playlist
// menu does:
//   - the volume turns up for a step up and down for a step down, as + and - do.
//   - the mini player's up next list moves its cursor, as the arrow keys do.
//   - the Up next panel moves its entries one row.
//   - the menu moves its cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Model) zoneScroll(tag any, key string) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case transport.VolumeZone:
		if key == keymap.Up {
			return m.keys.Volume("+", &m.state), true
		}

		return m.keys.Volume("-", &m.state), true
	case upnext.RowZone:
		return m.view.upNext.MiniKey(key, &m.state), true
	case upnext.PanelZone:
		m.view.upNext.Wheel(zone.Rows, key, &m.state)

		return nil, true
	case menuItemZone, menuBoxZone:
		cmd, _ := m.menuKey(key)

		return cmd, true
	default:
		return nil, false
	}
}

// toggleSettings closes the Settings view while it shows, and otherwise opens it in place of the
// open view, the search or the Now playing view.
//
// Returns:
//   - tea.Cmd: the read of the settings, or nil.
func (m *Model) toggleSettings() tea.Cmd {
	if m.view.settings != nil {
		m.closeSettings()

		return nil
	}

	m.leaveSearch()
	m.view.nowPlaying.Close()

	return m.openSettings()
}

// focusSearch opens the Search view with the input in focus, or moves the focus back to the input
// while the results have it.
func (m *Model) focusSearch() {
	if !m.view.search.Showing() {
		m.closeCovers()
		m.openSearch()
	}

	m.view.search.FocusInput()
}

// toggleNowPlaying opens the Now playing view in place of the open view, the search or the
// Settings view, or closes it while it shows, as its key does.
func (m *Model) toggleNowPlaying() {
	if m.view.nowPlaying.Showing() {
		m.view.nowPlaying.Close()

		return
	}

	m.leaveSearch()
	m.closeSettings()

	m.view.nowPlaying.Show()
}
