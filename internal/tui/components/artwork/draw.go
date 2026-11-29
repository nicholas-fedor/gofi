// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// sixelBlank is the text of a cell a sixel image is drawn over: the blank braille pattern. Like a
// space it shows nothing, but it differs from one.
const sixelBlank = "\u2800"

// DrawCover fills the area with the cover art placeholder and draws the cover over it.
//
// A nil cover leaves the placeholder, as one that has not loaded does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the placeholder, where the cover goes.
//   - tile: the cover, or nil.
//   - pal: the styles to draw with.
func DrawCover(cv *canvas.Canvas, area *layout.Rect, tile *Tile, pal *style.Palette) {
	cv.Fill(area.Col, area.Row, area.Width, area.Height, pal.Art)
	DrawTile(cv, area, tile)
}

// DrawIdle draws the note glyph in the middle of a cover art placeholder that shows no cover.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the placeholder.
//   - pal: the styles to draw with.
func DrawIdle(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	note := pal.Style(theme.TextDim, theme.ArtPlaceholder, false)

	cv.Text(area.Col+(area.Width-1)/layout.Halves, area.Row+(area.Height-1)/layout.Halves, style.GlyphNote, note, 1)
}

// DrawTile draws a cover over its placeholder, from the tile's top left corner and cut to
// the area. Half-block cells draw the upper half block, its upper pixel's color as the
// foreground and its lower pixel's as the background. A kitty graphics image draws its
// placeholders over the placeholder's background, in the color that names the image. The
// terminal then shows the part of the image each cell names. A sixel image reserves its cells
// and places itself over them, when the area holds the whole tile. A nil tile draws nothing, so
// the placeholder stays.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the tile goes, which may be smaller than the tile.
//   - tile: the cover, or nil.
func DrawTile(cv *canvas.Canvas, area *layout.Rect, tile *Tile) {
	switch {
	case tile == nil:
	case tile.image != 0:
		drawPlaceholders(cv, area, tile)
	case tile.sixel != "":
		placeSixel(cv, area, tile)
	default:
		drawCells(cv, area, tile.cells)
	}
}

// drawCells draws a cover's half-block cells, cut to the area.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the tile goes.
//   - cells: the cover's cells row by row.
func drawCells(cv *canvas.Canvas, area *layout.Rect, cells [][]render.Cell) {
	for row, line := range cells[:min(area.Height, len(cells))] {
		for col, cell := range line[:min(area.Width, len(line))] {
			pixels := canvas.Style{FG: cell.Top, BG: cell.Bottom, Bold: false, Italic: false, Underline: false}

			cv.Text(area.Col+col, area.Row+row, render.HalfBlock, pixels, 1)
		}
	}
}

// drawPlaceholders draws the placeholders of a kitty graphics image over the tile's cells, cut
// to the area. Each names its row and column in the image.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the tile goes.
//   - tile: the cover, an image.
func drawPlaceholders(cv *canvas.Canvas, area *layout.Rect, tile *Tile) {
	for row := range min(area.Height, tile.size.Rows) {
		for col := range min(area.Width, tile.size.Cols) {
			at := cv.StyleAt(area.Col+col, area.Row+row)
			ink := canvas.Style{FG: tile.ink, BG: at.BG, Bold: false, Italic: false, Underline: false}

			cv.Text(area.Col+col, area.Row+row, graphics.Placeholder(row, col), ink, 1)
		}
	}
}

// placeSixel reserves the cells of a sixel image and places the image over them, for the model
// to draw once the frame is on the screen. The reserved cells hold a blank that differs from
// the placeholder's. So a frame that draws the placeholder or anything else there instead
// rewrites them, which clears the image. An area smaller than the tile keeps the placeholder,
// since the image cannot be cut to it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the tile goes.
//   - tile: the cover, a sixel image.
func placeSixel(cv *canvas.Canvas, area *layout.Rect, tile *Tile) {
	if area.Width < tile.size.Cols || area.Height < tile.size.Rows {
		return
	}

	for row := range tile.size.Rows {
		for col := range tile.size.Cols {
			at := cv.StyleAt(area.Col+col, area.Row+row)
			blank := canvas.Style{FG: nil, BG: at.BG, Bold: false, Italic: false, Underline: false}

			cv.Text(area.Col+col, area.Row+row, sixelBlank, blank, 1)
		}
	}

	cv.Picture(area.Col, area.Row, tile.size.Cols, tile.size.Rows, tile)
}
