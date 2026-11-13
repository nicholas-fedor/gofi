// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// Zones are the zones the parts of a player take clicks and the wheel with. The players mark
// their parts with them, and the caller acts on a click on each.
type Zones struct {
	// Control returns the zone of a transport control, by the playback key it stands for: space,
	// n, p, s or r.
	Control func(key string) any
	// Volume is the zone of the volume, which the wheel turns up and down.
	Volume any
	// Seek is the zone of the progress bar of a track with a length, which a click or a drag
	// seeks along.
	Seek any
	// NowView is the zone of the info block, which opens the Now playing view.
	NowView any
	// QueueView is the zone of the next track and the Next label, which open the Queue view.
	QueueView any
	// UpNextRow returns the zone of a row of the mini player's up next list, by its position in
	// the list.
	UpNextRow func(index int) any
	// UpNextEntry returns the zone of an entry of the Up next panel, by its ID in the queue and
	// how many entries the panel shows.
	UpNextEntry func(id uint64, rows int) any
}

// controlPad is how far a control's zone reaches past its glyphs on either side, so a click next
// to a narrow glyph still hits it.
const controlPad = 1

// MarkInfoBlock marks the rows of a player's info block, each as far as it may run. A click on
// the title, the artist or the album then opens the Now playing view.
//
// Parameters:
//   - cv: the canvas to mark.
//   - col: the first column of the block.
//   - row: the title row.
//   - tr: the controls beside the block.
//   - zones: the zones to mark with.
func MarkInfoBlock(cv *canvas.Canvas, col, row int, tr Transport, zones *Zones) {
	for i, end := range infoEnds(tr) {
		cv.Mark(col, row+i, end-col, 1, zones.NowView)
	}
}

// markTransport marks the controls tr places, each with a cell either side. Shuffle and repeat
// are marked across their boxes where tr has them. The play/pause button is marked across its
// box when it has one.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - repeat: the repeat glyph, whose width the plain repeat control takes.
//   - zones: the zones to mark with.
func markTransport(cv *canvas.Canvas, tr Transport, repeat string, zones *Zones) {
	markModes(cv, tr, repeat, zones)
	padded(cv, tr, tr.prevCol(), skipWidth, zones.Control("p"))
	padded(cv, tr, tr.nextCol(), skipWidth, zones.Control("n"))

	if tr.Boxed {
		width := tr.buttonEnd() - tr.buttonStart()
		cv.Mark(tr.buttonStart(), tr.Row-1, width, layout.BlockRows, zones.Control(keymap.Space))

		return
	}

	cv.Mark(tr.buttonStart(), tr.Row, tr.buttonEnd()-tr.buttonStart(), 1, zones.Control(keymap.Space))
}
