// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// transportZone is a control of a player, or the Queue view's repeat button, which does what its
// playback key does.
type transportZone struct {
	// key is the playback key the control stands for: space, n, p, s or r.
	key string
}

// volumeZone is the volume of a player, which the wheel turns up and down.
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

// Player zone geometry.
const (
	// controlPad is how far a control's zone reaches past its glyphs on either side, so a click
	// next to a narrow glyph still hits it.
	controlPad = 1
)

// The players' zones take clicks, and the volume and the up next rows take the wheel.
var (
	_ clicker  = transportZone{key: ""}
	_ scroller = volumeZone{}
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

// scroll turns the volume up for a step up and down for a step down, as + and - do.
//
// Parameters:
//   - model: the model.
//   - key: upKey or downKey.
//
// Returns:
//   - tea.Cmd: the volume command.
func (volumeZone) scroll(model *Model, key string) tea.Cmd {
	if key == upKey {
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
	if model.view.nowPlaying.open {
		model.view.nowPlaying.open = false

		return nil
	}

	cmd := model.leaveSearch()

	model.closeSettings()

	model.view.nowPlaying.open = true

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
//   - key: upKey or downKey.
//
// Returns:
//   - tea.Cmd: nil.
func (upNextRowZone) scroll(model *Model, key string) tea.Cmd {
	return model.upNextKey(key)
}

// markTransport marks the controls tr places, each padded by controlPad, and the play/pause
// button across its box when it has one.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - repeat: the repeat glyph, whose width the repeat control takes.
func markTransport(cv *canvas.Canvas, tr transport, repeat string) {
	padded := func(col, width int, key string) {
		cv.Mark(col-controlPad, tr.row, width+controlPad+controlPad, 1, transportZone{key: key})
	}

	padded(tr.shuffleCol(), 1, "s")
	padded(tr.prevCol(), skipWidth, "p")
	padded(tr.nextCol(), skipWidth, "n")
	padded(tr.repeatCol(), canvas.Width(repeat), "r")

	if tr.boxed {
		cv.Mark(tr.buttonStart(), tr.row-1, tr.buttonEnd()-tr.buttonStart(), blockRows, transportZone{key: spaceKey})

		return
	}

	cv.Mark(tr.buttonStart(), tr.row, tr.buttonEnd()-tr.buttonStart(), 1, transportZone{key: spaceKey})
}

// markInfoBlock marks the rows of a player's info block, each as far as it may run, so a click on
// the title, the artist or the album opens the Now playing view.
//
// Parameters:
//   - cv: the canvas to mark.
//   - col: the left column of the block.
//   - row: the title row.
//   - tr: the controls beside the block, which end its rows.
func markInfoBlock(cv *canvas.Canvas, col, row int, tr transport) {
	for i, end := range infoEnds(tr) {
		cv.Mark(col, row+i, end-col, 1, nowViewZone{})
	}
}
