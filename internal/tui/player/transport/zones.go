// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// ControlZone is a control of a player, or the Queue view's repeat button, which does what its
// playback key does.
type ControlZone struct {
	// Key is the playback key the control stands for: space, n, p, s or r.
	Key string
}

// VolumeZone is the volume of a player, which the wheel turns up and down and a click mutes.
type VolumeZone struct{}

// EndZone is the time at the end of a player's progress, which a click turns between the length
// and the time left.
type EndZone struct{}

// FavoriteZone is the favorite star of a player, which a click turns on and off for what plays.
type FavoriteZone struct{}

// controlPad is how far a control's zone reaches past its glyphs on either side, so a click next
// to a narrow glyph still hits it.
const controlPad = 1

// markTransport marks the controls tr places. Shuffle, repeat and the star are marked across their
// icons, and each skip control with a cell either side. The play/pause button is marked across its box
// when it has one.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
func markTransport(cv *canvas.Canvas, tr Transport) {
	cv.Mark(tr.ShuffleCol(), tr.Row, artwork.ControlIconWidth, 1, ControlZone{Key: keymap.Shuffle})
	cv.Mark(tr.repeatStart(), tr.Row, artwork.ControlIconWidth, 1, ControlZone{Key: keymap.Repeat})
	cv.Mark(tr.starStart(), tr.Row, artwork.ControlIconWidth, 1, FavoriteZone{})
	padded(cv, tr, tr.prevCol(), skipWidth, ControlZone{Key: "p"})
	padded(cv, tr, tr.nextCol(), skipWidth, ControlZone{Key: "n"})

	if tr.Boxed {
		width := tr.ButtonEnd() - tr.ButtonStart()
		cv.Mark(tr.ButtonStart(), tr.Row-1, width, layout.BlockRows, ControlZone{Key: keymap.Space})

		return
	}

	cv.Mark(tr.ButtonStart(), tr.Row, tr.ButtonEnd()-tr.ButtonStart(), 1, ControlZone{Key: keymap.Space})
}

// padded marks a control on the controls' row: its glyphs and a cell either side.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - col: the first column of the control's glyphs.
//   - width: the width of its glyphs.
//   - tag: the zone of the control.
func padded(cv *canvas.Canvas, tr Transport, col, width int, tag any) {
	cv.Mark(col-controlPad, tr.Row, width+controlPad+controlPad, 1, tag)
}
