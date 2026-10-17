// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/icon"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// modeStyle is the styles of the shuffle and repeat controls.
type modeStyle struct {
	// shuffle is the style of shuffle.
	shuffle canvas.Style
	// repeat is the style of repeat.
	repeat canvas.Style
}

// Mode icon geometry, from the design's player boards.
const (
	// modeIconWidth is the width of the shuffle and repeat icons, the width of a skip control.
	modeIconWidth = 2
	// modeIconMinWidth is the narrowest block player whose shuffle and repeat are icons. The
	// block mini players below it keep the plain glyphs.
	modeIconMinWidth = 80
)

// shuffleStart returns the first column of the shuffle control.
//
// Returns:
//   - int: the column of the shuffle icon, or of the plain glyph.
func (tr transport) shuffleStart() int {
	if tr.icons {
		return tr.prevCol() - skipGap - modeIconWidth
	}

	return tr.prevCol() - tr.gap - 1
}

// repeatStart returns the first column of the repeat control.
//
// Returns:
//   - int: the column of the repeat icon, or of the plain glyph.
func (tr transport) repeatStart() int {
	if tr.icons {
		return tr.nextCol() + skipWidth + skipGap
	}

	return tr.nextCol() + skipWidth + tr.gap
}

// iconsEnd returns the column just right of the repeat icon.
//
// Returns:
//   - int: the column after the icon.
func (tr transport) iconsEnd() int {
	return tr.repeatStart() + modeIconWidth
}

// modeStyles returns the styles of the shuffle and repeat controls: the accent while a mode is
// on, and text-dim while it is off, or the border color for off icons while nothing is current,
// as the idle play/pause box is drawn.
//
// Parameters:
//   - tr: where the controls go.
//   - st: the playback state, for the modes.
//   - pal: the styles to draw with.
//
// Returns:
//   - modeStyle: the styles.
func modeStyles(tr transport, st *playback.State, pal *style.Palette) modeStyle {
	off := pal.Dim
	if _, ok := current(st); !ok && tr.icons {
		off = pal.Border
	}

	styles := modeStyle{shuffle: off, repeat: off}

	if st.Shuffle {
		styles.shuffle = pal.Accent
	}

	if repeatOn(st.Repeat) {
		styles.repeat = pal.Accent
	}

	return styles
}

// drawModeIcons covers the shuffle and repeat glyphs with their pictures, in the glyphs' colors
// on the panel behind them. An icon with no picture keeps its glyph.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - mode: the repeat mode, which picks repeat or repeat one.
//   - icons: the pictures, or nil.
//   - shuffle: the color of the shuffle glyph.
//   - repeat: the color of the repeat glyph.
func drawModeIcons(
	cv *canvas.Canvas, tr transport, mode playback.Repeat, icons *modeIcons, shuffle, repeat color.Color,
) {
	shape := icon.Repeat
	if mode == playback.RepeatOne {
		shape = icon.RepeatOne
	}

	for _, each := range []struct {
		ink   color.Color
		shape icon.Shape
		col   int
	}{
		{ink: shuffle, shape: icon.Shuffle, col: tr.shuffleStart()},
		{ink: repeat, shape: shape, col: tr.repeatStart()},
	} {
		area := layout.Rect{Col: each.col, Row: tr.row, Width: modeIconWidth, Height: 1}

		drawArtTile(cv, &area, icons.tile(each.shape, each.ink, cv.StyleAt(each.col, tr.row).BG))
	}
}

// markModes marks the shuffle and repeat controls: each whole icon when tr has them, or else
// each glyph padded by controlPad.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - repeat: the repeat glyph, whose width the plain repeat control takes.
func markModes(cv *canvas.Canvas, tr transport, repeat string) {
	if tr.icons {
		cv.Mark(tr.shuffleStart(), tr.row, modeIconWidth, 1, transportZone{key: keymap.Shuffle})
		cv.Mark(tr.repeatStart(), tr.row, modeIconWidth, 1, transportZone{key: keymap.Repeat})

		return
	}

	padded(cv, tr, tr.shuffleCol(), 1, keymap.Shuffle)
	padded(cv, tr, tr.repeatCol(), canvas.Width(repeat), keymap.Repeat)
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
