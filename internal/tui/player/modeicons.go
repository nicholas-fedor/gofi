// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// modeStyle is the styles of the shuffle and repeat controls.
type modeStyle struct {
	// shuffle is the style of shuffle.
	shuffle canvas.Style
	// repeat is the style of repeat.
	repeat canvas.Style
}

// modeIconMinWidth is the narrowest block player whose shuffle and repeat are icons, from the
// design's player boards. The block mini players below it keep the plain glyphs.
const modeIconMinWidth = 80

// shuffleStart returns the first column of the shuffle control.
//
// Returns:
//   - int: the column of the shuffle icon, or of the plain glyph.
func (tr Transport) shuffleStart() int {
	if tr.Icons {
		return tr.prevCol() - skipGap - artwork.ModeIconWidth
	}

	return tr.prevCol() - tr.Gap - 1
}

// repeatStart returns the first column of the repeat control.
//
// Returns:
//   - int: the column of the repeat icon, or of the plain glyph.
func (tr Transport) repeatStart() int {
	if tr.Icons {
		return tr.nextCol() + skipWidth + skipGap
	}

	return tr.nextCol() + skipWidth + tr.Gap
}

// iconsEnd returns the column just right of the repeat icon.
//
// Returns:
//   - int: the column after the icon.
func (tr Transport) iconsEnd() int {
	return tr.repeatStart() + artwork.ModeIconWidth
}

// modeStyles returns the styles of the shuffle and repeat controls. A mode takes the accent while
// it is on and text-dim while it is off. While nothing is current, an off icon takes the border
// color, as the idle play/pause box is drawn.
//
// Parameters:
//   - tr: where the controls go.
//   - st: the playback state, for the modes.
//   - pal: the styles to draw with.
//
// Returns:
//   - modeStyle: the styles.
func modeStyles(tr Transport, st *playback.State, pal *style.Palette) modeStyle {
	off := pal.Dim
	if _, ok := st.NowPlaying(); !ok && tr.Icons {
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
	cv *canvas.Canvas, tr Transport, mode queue.Repeat, icons *artwork.ModeIcons, shuffle, repeat color.Color,
) {
	shape := icon.Repeat
	if mode == queue.RepeatOne {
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
		area := layout.Rect{Col: each.col, Row: tr.Row, Width: artwork.ModeIconWidth, Height: 1}

		artwork.DrawTile(cv, &area, icons.Tile(each.shape, each.ink, cv.StyleAt(each.col, tr.Row).BG))
	}
}

// markModes marks the shuffle and repeat controls: each whole icon when tr has them, or else
// each glyph with a cell either side.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - repeat: the repeat glyph, whose width the plain repeat control takes.
//   - zones: the zones the controls take clicks with.
func markModes(cv *canvas.Canvas, tr Transport, repeat string, zones *Zones) {
	if tr.Icons {
		cv.Mark(tr.shuffleStart(), tr.Row, artwork.ModeIconWidth, 1, zones.Control(keymap.Shuffle))
		cv.Mark(tr.repeatStart(), tr.Row, artwork.ModeIconWidth, 1, zones.Control(keymap.Repeat))

		return
	}

	padded(cv, tr, tr.shuffleCol(), 1, zones.Control(keymap.Shuffle))
	padded(cv, tr, tr.repeatCol(), canvas.Width(repeat), zones.Control(keymap.Repeat))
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
