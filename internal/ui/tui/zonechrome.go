// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// tabZone opens a view: a row of the sidebar, the SOURCES header, or a tab of the tab strip.
type tabZone struct {
	// tab is the view the zone opens.
	tab tab
}

// sourceZone lists a source of the sidebar, as pickSource does.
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

// searchScopeZone is the scope at the right of the open search box.
type searchScopeZone struct{}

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
	_ clicker = searchScopeZone{}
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

// click lists the source, as pickSource does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when it is listed already.
func (z sourceZone) click(model *Model) tea.Cmd {
	return model.pickSource(z.index)
}

// click asks to add a source, as the Sources view's add key does.
//
// Returns:
//   - tea.Cmd: the command that delivers a [sourcesview.AddAskMsg].
func (addSourceZone) click(*Model) tea.Cmd {
	return func() tea.Msg { return sourcesview.AddAskMsg{} }
}

// click closes the Settings view while it shows, and otherwise opens it in place of the open
// view, the search or the Now playing view.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands of closing the search and the read of the settings, or nil.
func (settingsZone) click(model *Model) tea.Cmd {
	if model.view.settings != nil {
		model.closeSettings()

		return nil
	}

	cmd := model.leaveSearch()

	model.view.nowPlaying.Open = false

	return tea.Batch(cmd, model.openSettings())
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
	if !model.view.searching {
		model.closeCovers()
		model.openSearch()
	}

	model.view.typing = true

	return nil
}

// click searches the next scope, as ] does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that starts the search in the new scope, or nil.
func (searchScopeZone) click(model *Model) tea.Cmd {
	return model.view.search.cycleScope(1)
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
	all := m.lineup.all()
	if index < 0 || index >= len(all) {
		return nil
	}

	src := &all[index]
	shown := m.view.tab == tabPlaylists && !tabHidden(&m.view)

	switch {
	case src.Lists != nil && (src.PlaylistsOnly || shown):
		return tea.Batch(m.goTo(tabPlaylists), m.choosePlaylists(src.Key))
	case shown:
		return tea.Batch(m.goTo(tabAlbums), m.switchSource(func() bool { return m.lineup.choose(src.Key) }))
	default:
		return m.switchSource(func() bool { return m.lineup.choose(src.Key) })
	}
}

// goTo opens a view of the compact and full layouts from wherever the main panel shows, as the
// view's number key does: the search stops, and the Now playing and Settings views close, putting
// back a theme preview, before the view opens.
//
// Parameters:
//   - next: the view to open.
//
// Returns:
//   - tea.Cmd: the commands of closing the search and of opening the view, or nil.
func (m *Model) goTo(next tab) tea.Cmd {
	closing := m.leaveSearch()

	m.closeCovers()

	return tea.Batch(closing, m.openTab(next))
}

// leaveSearch closes the Search view while it shows.
//
// Returns:
//   - tea.Cmd: the commands for the albums the tab under it may now show, or nil.
func (m *Model) leaveSearch() tea.Cmd {
	if !m.view.searching {
		return nil
	}

	return m.closeSearch()
}
