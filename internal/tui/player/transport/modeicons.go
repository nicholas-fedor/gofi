// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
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

// ShuffleCol returns the first column of the shuffle icon.
//
// Returns:
//   - int: the column.
func (tr Transport) ShuffleCol() int {
	return tr.prevCol() - skipGap - artwork.ModeIconWidth
}

// repeatStart returns the first column of the repeat icon.
//
// Returns:
//   - int: the column.
func (tr Transport) repeatStart() int {
	return tr.nextCol() + skipWidth + skipGap
}

// modeStyles returns the styles of the shuffle and repeat controls. A mode takes the accent while
// it is on and text-dim while it is off. While nothing is current, an off icon takes the border
// color, as the idle play/pause box is drawn.
//
// Parameters:
//   - st: the playback state, for the modes.
//   - pal: the styles to draw with.
//
// Returns:
//   - modeStyle: the styles.
func modeStyles(st *playback.State, pal *style.Palette) modeStyle {
	off := pal.Dim
	if _, ok := st.NowPlaying(); !ok {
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
		{ink: shuffle, shape: icon.Shuffle, col: tr.ShuffleCol()},
		{ink: repeat, shape: shape, col: tr.repeatStart()},
	} {
		area := layout.Rect{Col: each.col, Row: tr.Row, Width: artwork.ModeIconWidth, Height: 1}

		artwork.DrawTile(cv, &area, icons.Tile(each.shape, each.ink, cv.StyleAt(each.col, tr.Row).BG))
	}
}
