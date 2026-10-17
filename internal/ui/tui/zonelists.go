// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// albumRowZone is a row of the Albums list.
type albumRowZone struct {
	// index is the album's place in the listing.
	index int
}

// gridCardZone is a card of the Albums grid.
type gridCardZone struct {
	// index is the album's place in the listing.
	index int
}

// detailRowZone is a track row of the album detail.
type detailRowZone struct {
	// index is the track's place on the album.
	index int
}

// The list rows take clicks, double-clicks and the wheel.
var (
	_ clicker  = albumRowZone{index: 0}
	_ opener   = albumRowZone{index: 0}
	_ scroller = albumRowZone{index: 0}
	_ clicker  = gridCardZone{index: 0}
	_ opener   = gridCardZone{index: 0}
	_ scroller = gridCardZone{index: 0}
	_ clicker  = detailRowZone{index: 0}
	_ opener   = detailRowZone{index: 0}
	_ scroller = detailRowZone{index: 0}
)

// click selects the album.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the albums the list may now show, or nil.
func (z albumRowZone) click(model *Model) tea.Cmd {
	sh := model.view.openShelf()

	sh.albumList.Point(z.index, listRows(model.height), sh.albums.Bound())
	sh.follow(listRows(model.height))

	return model.loadShelf()
}

// open opens the album's detail, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the album's tracks, or nil.
func (z albumRowZone) open(model *Model) tea.Cmd {
	return tea.Batch(z.click(model), model.openShelfDetail())
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: the commands for the albums the list may now show, or nil.
func (albumRowZone) scroll(model *Model, key string) tea.Cmd {
	if model.view.tab == tabPlaylists {
		return model.playlistKey(key)
	}

	return model.albumKey(key)
}

// click selects the album.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that fetches the albums the grid shows, or nil.
func (z gridCardZone) click(model *Model) tea.Cmd {
	sh := model.view.openShelf()

	return sh.grid.point(sh.albums, &sh.albumList, z.index)
}

// open opens the album's detail, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the album's tracks, or nil.
func (z gridCardZone) open(model *Model) tea.Cmd {
	return tea.Batch(z.click(model), model.openShelfDetail())
}

// scroll moves the cursor a card row up or down, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: the command that fetches the albums the grid shows, or nil.
func (gridCardZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.gridKey(key)

	return cmd
}

// click selects the track.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z detailRowZone) click(model *Model) tea.Cmd {
	if detail := model.view.openShelf().detail; detail != nil {
		detail.pos.Point(z.index, detail.rows, len(detail.tracks))
	}

	return nil
}

// open plays the album from the track, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
func (z detailRowZone) open(model *Model) tea.Cmd {
	detail := model.view.openShelf().detail
	if detail == nil {
		return nil
	}

	z.click(model)

	return detail.play()
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (detailRowZone) scroll(model *Model, key string) tea.Cmd {
	detail := model.view.openShelf().detail
	if detail == nil {
		return nil
	}

	cmd, _ := detail.key(key)

	return cmd
}
