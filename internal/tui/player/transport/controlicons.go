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

// controlIcon is a control that a picture covers: the picture, its color and its first column.
type controlIcon struct {
	// ink is the color of the picture.
	ink color.Color
	// shape is the picture.
	shape icon.Shape
	// col is the first column of the control.
	col int
}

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

// controlIcons returns the controls that pictures cover: shuffle, repeat in its mode, and the
// favorite star where it shows.
//
// Parameters:
//   - st: the playback state, for the repeat mode and what follows the controls.
//   - star: the favorite icon.
//   - styles: the colors of the controls' glyphs.
//
// Returns:
//   - []controlIcon: the controls, left to right.
func (tr Transport) controlIcons(st *playback.State, star icon.Shape, styles controlStyle) []controlIcon {
	repeat := icon.Repeat
	if st.Repeat == queue.RepeatOne {
		repeat = icon.RepeatOne
	}

	controls := []controlIcon{
		{ink: styles.shuffle.FG, shape: icon.Shuffle, col: tr.ShuffleCol()},
		{ink: styles.repeat.FG, shape: repeat, col: tr.repeatStart()},
	}

	if tr.starShown(st) {
		controls = append(controls, controlIcon{ink: styles.star.FG, shape: star, col: tr.starStart()})
	}

	return controls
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

// drawControlIcons covers the controls' glyphs with their pictures, in the glyphs' colors on the
// panel behind them. A control with no picture keeps its glyph.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the controls' row.
//   - controls: the controls to cover.
//   - icons: the pictures, or nil.
func drawControlIcons(cv *canvas.Canvas, row int, controls []controlIcon, icons *artwork.ControlIcons) {
	for _, each := range controls {
		area := layout.Rect{Col: each.col, Row: row, Width: artwork.ControlIconWidth, Height: 1}

		artwork.DrawTile(cv, &area, icons.Tile(each.shape, each.ink, cv.StyleAt(each.col, row).BG))
	}
}
