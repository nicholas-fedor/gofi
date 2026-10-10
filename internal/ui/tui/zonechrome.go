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

// sourceZone makes a source of the sidebar active.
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

// click makes the source active, as the source menu does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when it is active already.
func (z sourceZone) click(model *Model) tea.Cmd {
	return model.switchSource(func() bool { return model.lineup.choose(z.index) })
}

// click asks to add a source, as the Sources view's add key does.
//
// Returns:
//   - tea.Cmd: the command that delivers an addSourceMsg.
func (addSourceZone) click(*Model) tea.Cmd {
	return func() tea.Msg { return addSourceMsg{} }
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

	model.view.nowPlaying.open = false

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
	model.view.help.open = true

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
	model.view.help.open = false

	return nil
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
