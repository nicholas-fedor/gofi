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

// controlStyle is the styles of the shuffle, repeat and favorite controls.
type controlStyle struct {
	// shuffle is the style of shuffle.
	shuffle canvas.Style
	// repeat is the style of repeat.
	repeat canvas.Style
	// star is the style of the favorite star.
	star canvas.Style
}

// ShuffleCol returns the first column of the shuffle icon.
//
// Returns:
//   - int: the column.
func (tr Transport) ShuffleCol() int {
	return tr.prevCol() - skipGap - artwork.ControlIconWidth
}

// repeatStart returns the first column of the repeat icon.
//
// Returns:
//   - int: the column.
func (tr Transport) repeatStart() int {
	return tr.nextCol() + skipWidth + skipGap
}

// starStart returns the first column of the favorite star, 2 cells after the repeat icon.
//
// Returns:
//   - int: the column.
func (tr Transport) starStart() int {
	return tr.repeatStart() + artwork.ControlIconWidth + skipGap
}

// controlStyles returns the styles of the shuffle, repeat and favorite controls. A mode takes the
// accent while it is on and text-dim while it is off, and so does the star while what plays is a
// favorite and while it is not. While nothing is current, an off icon takes the border color, as
// the idle play/pause box is drawn.
//
// Parameters:
//   - st: the playback state, for the modes.
//   - star: the favorite icon, [icon.Star] for a favorite.
//   - pal: the styles to draw with.
//
// Returns:
//   - controlStyle: the styles.
func controlStyles(st *playback.State, star icon.Shape, pal *style.Palette) controlStyle {
	off := pal.Dim
	if _, ok := st.NowPlaying(); !ok {
		off = pal.Border
	}

	styles := controlStyle{shuffle: off, repeat: off, star: off}

	if star == icon.Star {
		styles.star = pal.Accent
	}

	if st.Shuffle {
		styles.shuffle = pal.Accent
	}

	if repeatOn(st.Repeat) {
		styles.repeat = pal.Accent
	}

	return styles
}

// drawControlIcons covers the shuffle, repeat and favorite glyphs with their pictures, in the glyphs'
// colors on the panel behind them. An icon with no picture keeps its glyph.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - mode: the repeat mode, which picks repeat or repeat one.
//   - star: the favorite icon.
//   - icons: the pictures, or nil.
//   - styles: the colors of the glyphs.
func drawControlIcons(
	cv *canvas.Canvas, tr Transport, mode queue.Repeat, star icon.Shape, icons *artwork.ControlIcons,
	styles controlStyle,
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
		{ink: styles.shuffle.FG, shape: icon.Shuffle, col: tr.ShuffleCol()},
		{ink: styles.repeat.FG, shape: shape, col: tr.repeatStart()},
		{ink: styles.star.FG, shape: star, col: tr.starStart()},
	} {
		area := layout.Rect{Col: each.col, Row: tr.Row, Width: artwork.ControlIconWidth, Height: 1}

		artwork.DrawTile(cv, &area, icons.Tile(each.shape, each.ink, cv.StyleAt(each.col, tr.Row).BG))
	}
}
