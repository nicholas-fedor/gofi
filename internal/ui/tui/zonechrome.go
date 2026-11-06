// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// tabZone opens a view: a row of the sidebar, the SOURCES header, or a tab of the tab strip.
type tabZone struct {
	// tab is the view the zone opens.
	tab tab
}

// sourceZone lists a source of the sidebar on the Playlists view or as the active source.
type sourceZone struct {
	// index is the source's position in display order.
	index int
}

// addSourceZone asks to add a source: the sidebar's Add source row and the Sources view's
// button.
type addSourceZone struct{}

// settingsZone opens and closes the Settings view, from the sidebar's last row.
type settingsZone struct{}

// searchBoxZone is the search box in the header, which opens the Search view.
type searchBoxZone struct{}

// helpZone is the help hint in the header, which opens the help overlay.
type helpZone struct{}

// helpCloseZone covers the window while the help overlay shows, so any click closes it.
type helpCloseZone struct{}

// The header's, the tab strip's and the sidebar's zones take clicks.
var (
	_ clicker = tabZone{tab: 0}
	_ clicker = sourceZone{index: 0}
	_ clicker = addSourceZone{}
	_ clicker = settingsZone{}
	_ clicker = searchBoxZone{}
	_ clicker = helpZone{}
	_ clicker = helpCloseZone{}
)

// click opens the view, as its number key does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (z tabZone) click(model *Model) tea.Cmd {
	return model.goTo(z.tab)
}

// click lists the source on the Playlists view or as the active source.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when it is listed already.
func (z sourceZone) click(model *Model) tea.Cmd {
	return model.pickSource(z.index)
}

// click opens the add source menu over the Sources view, as the Sources view's add key does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command the Sources view starts as it opens, or nil.
func (addSourceZone) click(model *Model) tea.Cmd {
	return model.openAddMenu()
}

// click closes the Settings view while it shows, and otherwise opens it in place of the open
// view, the search or the Now playing view.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the read of the settings, or nil.
func (settingsZone) click(model *Model) tea.Cmd {
	if model.view.settings != nil {
		model.closeSettings()

		return nil
	}

	model.leaveSearch()
	model.view.nowPlaying.Close()

	return model.openSettings()
}

// click opens the Search view with the input in focus, or moves the focus back to the input
// while the results have it.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (searchBoxZone) click(model *Model) tea.Cmd {
	if !model.view.search.Showing() {
		model.closeCovers()
		model.openSearch()
	}

	model.view.search.FocusInput()

	return nil
}

// click opens the help overlay.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (helpZone) click(model *Model) tea.Cmd {
	model.view.help.Open = true

	return nil
}

// click closes the help overlay.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (helpCloseZone) click(model *Model) tea.Cmd {
	model.view.help.Open = false

	return nil
}

// pickSource lists a source of the sidebar, as a click on its row does. A source that keeps
// playlists alone, such as YouTube, opens the Playlists view on it, and so does any source that
// keeps playlists while that view shows. Any other source becomes the active source, and the
// Albums tab opens on it in place of the Playlists view.
//
// Parameters:
//   - index: the source's place in the sidebar.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil.
func (m *Model) pickSource(index int) tea.Cmd {
	all := m.lineup.All()
	if index < 0 || index >= len(all) {
		return nil
	}

	src := &all[index]
	shown := m.view.tab == tabPlaylists && !tabHidden(&m.view)

	switch {
	case src.Lists != nil && (src.PlaylistsOnly || shown):
		return tea.Batch(m.goTo(tabPlaylists), m.view.lists.Choose(src.Key))
	case shown:
		return tea.Batch(m.goTo(tabAlbums), m.switchSource(func() bool { return m.lineup.Choose(src.Key) }))
	default:
		return m.switchSource(func() bool { return m.lineup.Choose(src.Key) })
	}
}

// goTo opens a view of the compact and full layouts from wherever the main panel shows, as the
// view's number key does. Before the view opens, the search stops. The Now playing and Settings
// views close, and a theme preview is put back.
//
// Parameters:
//   - next: the view to open.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (m *Model) goTo(next tab) tea.Cmd {
	m.leaveSearch()
	m.closeCovers()

	return m.openTab(next)
}

// leaveSearch closes the Search view while it shows.
func (m *Model) leaveSearch() {
	if m.view.search.Showing() {
		m.view.search.Close()
	}
}
