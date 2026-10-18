// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// playlistRowZone is a row of the Playlists list.
type playlistRowZone struct {
	// index is the playlist's place in the listing.
	index int
}

// playlistCardZone is a card of the Playlists grid.
type playlistCardZone struct {
	// index is the playlist's place in the listing.
	index int
}

// The list rows and the cards take clicks, double-clicks and the wheel.
var (
	_ clicker  = playlistRowZone{index: 0}
	_ opener   = playlistRowZone{index: 0}
	_ scroller = playlistRowZone{index: 0}
	_ clicker  = playlistCardZone{index: 0}
	_ opener   = playlistCardZone{index: 0}
	_ scroller = playlistCardZone{index: 0}
)

// click selects the playlist.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the playlists the list may now show, or nil.
func (z playlistRowZone) click(model *Model) tea.Cmd {
	lists := model.view.lists

	lists.list.Point(z.index, listRows(model.height), lists.playlists.Bound())
	lists.follow(listRows(model.height))

	return model.loadPlaylists()
}

// open opens the playlist's detail, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the playlist's tracks, or nil.
func (z playlistRowZone) open(model *Model) tea.Cmd {
	return tea.Batch(z.click(model), model.openPlaylist())
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: the commands for the playlists the list may now show, or nil.
func (playlistRowZone) scroll(model *Model, key string) tea.Cmd {
	return model.playlistKey(key)
}

// click selects the playlist.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that fetches the playlists the grid shows, or nil.
func (z playlistCardZone) click(model *Model) tea.Cmd {
	lists := model.view.lists

	return model.fetchPlaylists(lists.grid.Point(lists.playlists, &lists.list, z.index))
}

// open opens the playlist's detail, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the playlist's tracks, or nil.
func (z playlistCardZone) open(model *Model) tea.Cmd {
	return tea.Batch(z.click(model), model.openPlaylist())
}

// scroll moves the cursor a card row up or down, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: the command that fetches the playlists the grid shows, or nil.
func (playlistCardZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.gridKey(key)

	return cmd
}
