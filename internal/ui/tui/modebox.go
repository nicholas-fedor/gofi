// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Mode box geometry, from the design's player boards.
const (
	// modeBoxWidth is the width of the shuffle and repeat boxes: a side bar, three cells and a
	// side bar.
	modeBoxWidth = 5
	// modeGlyphInset is how far a mode's glyph sits from its box's left side, in the box's middle
	// column. Repeat one's 1 takes the cell after it.
	modeGlyphInset = 2
	// modeBoxMinWidth is the narrowest block player whose shuffle and repeat are boxes. The block
	// mini players below it keep the plain glyphs.
	modeBoxMinWidth = 80
)

// shuffleStart returns the first column of the shuffle control.
//
// Returns:
//   - int: the column of the shuffle box's left side, or of the plain glyph.
func (tr transport) shuffleStart() int {
	if tr.modes {
		return tr.prevCol() - skipGap - modeBoxWidth
	}

	return tr.prevCol() - tr.gap - 1
}

// repeatStart returns the first column of the repeat control.
//
// Returns:
//   - int: the column of the repeat box's left side, or of the plain glyph.
func (tr transport) repeatStart() int {
	if tr.modes {
		return tr.nextCol() + skipWidth + skipGap
	}

	return tr.nextCol() + skipWidth + tr.gap
}

// modesEnd returns the column just right of the repeat box.
//
// Returns:
//   - int: the column after the box's right side.
func (tr transport) modesEnd() int {
	return tr.repeatStart() + modeBoxWidth
}

// boxesEnd returns the column just right of what the controls draw on the rows above and below
// them: the repeat box with the mode boxes, or else the play/pause button.
//
// Returns:
//   - int: the column.
func (tr transport) boxesEnd() int {
	if tr.modes {
		return tr.modesEnd()
	}

	return tr.buttonEnd()
}

// drawModeBoxes draws the frames of the shuffle and repeat boxes when tr has them: in the accent
// while the mode is on, and in text-dim while it is off, or in the border color without a current
// track, as the idle play/pause box is drawn.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - st: the playback state, for the shuffle and repeat modes.
//   - pal: the styles to draw with.
func drawModeBoxes(cv *canvas.Canvas, tr transport, st *playback.State, pal *palette) {
	if !tr.modes {
		return
	}

	off := pal.dim
	if _, ok := current(st); !ok {
		off = pal.border
	}

	shuffle, repeat := off, off

	if st.Shuffle {
		shuffle = pal.accent
	}

	if repeatOn(st.Repeat) {
		repeat = pal.accent
	}

	drawFrame(cv, tr.shuffleStart(), tr.shuffleStart()+modeBoxWidth-1, tr.row, shuffle)
	drawFrame(cv, tr.repeatStart(), tr.modesEnd()-1, tr.row, repeat)
}

// drawFrame draws a rounded box from column left to column right, on the rows above and below
// row, with its side bars on row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - left: the column of the box's left side.
//   - right: the column of the box's right side.
//   - row: the row inside the box.
//   - style: the style of the box.
func drawFrame(cv *canvas.Canvas, left, right, row int, style canvas.Style) {
	rule := strings.Repeat(glyphRule, right-left-1)

	cv.Text(left, row-1, cornerTopLeft+rule+cornerTopRight, style, -1)
	cv.Text(left, row, edgeVertical, style, 1)
	cv.Text(right, row, edgeVertical, style, 1)
	cv.Text(left, row+1, cornerBottomLeft+rule+cornerBottomRight, style, -1)
}

// markModes marks the shuffle and repeat controls: each whole box across its three rows when tr
// has the boxes, or else each glyph padded by controlPad.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - repeat: the repeat glyph, whose width the plain repeat control takes.
func markModes(cv *canvas.Canvas, tr transport, repeat string) {
	if tr.modes {
		cv.Mark(tr.shuffleStart(), tr.row-1, modeBoxWidth, blockRows, transportZone{key: shuffleKey})
		cv.Mark(tr.repeatStart(), tr.row-1, modeBoxWidth, blockRows, transportZone{key: repeatKey})

		return
	}

	padded(cv, tr, tr.shuffleCol(), 1, shuffleKey)
	padded(cv, tr, tr.repeatCol(), canvas.Width(repeat), repeatKey)
}

// padded marks a control on the controls' row, its glyphs and controlPad cells either side.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - col: the first column of the control's glyphs.
//   - width: the width of its glyphs.
//   - key: the playback key it stands for.
func padded(cv *canvas.Canvas, tr transport, col, width int, key string) {
	cv.Mark(col-controlPad, tr.row, width+controlPad+controlPad, 1, transportZone{key: key})
}
