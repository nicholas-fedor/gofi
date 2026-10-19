// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
)

// transportZone is a control of a player, or the Queue view's repeat button, which does what its
// playback key does.
type transportZone struct {
	// key is the playback key the control stands for: space, n, p, s or r.
	key string
}

// volumeZone is the volume of a player, which the wheel turns up and down and a click mutes.
type volumeZone struct{}

// nowViewZone is the cover art and the track's info block, which open the Now playing view.
type nowViewZone struct{}

// queueViewZone is the next track at the right of a player, which opens the Queue view.
type queueViewZone struct{}

// upNextRowZone is a row of the mini player's up next list.
type upNextRowZone struct {
	// index is the entry's position in the up next list.
	index int
}

// The players' zones take clicks, and the volume and the up next rows take the wheel.
var (
	_ clicker  = transportZone{key: ""}
	_ scroller = volumeZone{}
	_ clicker  = volumeZone{}
	_ clicker  = nowViewZone{}
	_ clicker  = queueViewZone{}
	_ clicker  = upNextRowZone{index: 0}
	_ opener   = upNextRowZone{index: 0}
	_ scroller = upNextRowZone{index: 0}
)

// click does what the control's playback key does, wherever the focus is.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the controller command.
func (z transportZone) click(model *Model) tea.Cmd {
	return model.key(z.key)
}

// click mutes, or restores the volume from before the mute, as m does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the volume command.
func (volumeZone) click(model *Model) tea.Cmd {
	return model.mute()
}

// scroll turns the volume up for a step up and down for a step down, as + and - do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: the volume command.
func (volumeZone) scroll(model *Model, key string) tea.Cmd {
	if key == keymap.Up {
		return model.volume("+")
	}

	return model.volume("-")
}

// click opens the Now playing view in place of the open view, the search or the Settings view,
// or closes it while it shows, as its key does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands of closing the search, or nil.
func (nowViewZone) click(model *Model) tea.Cmd {
	if model.view.nowPlaying.Open {
		model.view.nowPlaying.Open = false

		return nil
	}

	cmd := model.leaveSearch()

	model.closeSettings()

	model.view.nowPlaying.Open = true

	return cmd
}

// click opens the Queue view.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands of closing the search, or nil.
func (queueViewZone) click(model *Model) tea.Cmd {
	return model.goTo(tabQueue)
}

// click puts the up next cursor on the entry.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z upNextRowZone) click(model *Model) tea.Cmd {
	model.view.cursor = z.index

	return nil
}

// open plays the entry, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the jump command.
func (z upNextRowZone) open(model *Model) tea.Cmd {
	model.view.cursor = z.index

	return model.jump()
}

// scroll moves the up next cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (upNextRowZone) scroll(model *Model, key string) tea.Cmd {
	return model.upNextKey(key)
}

// playerZones returns the zones the players mark their parts with.
//
// Returns:
//   - *player.Zones: the zones.
func playerZones() *player.Zones {
	return &player.Zones{
		Control:     func(key string) any { return transportZone{key: key} },
		Volume:      volumeZone{},
		Seek:        seekZone{},
		NowView:     nowViewZone{},
		QueueView:   queueViewZone{},
		UpNextRow:   func(index int) any { return upNextRowZone{index: index} },
		UpNextEntry: func(id uint64, rows int) any { return upNextPanelZone{id: id, rows: rows} },
	}
}
