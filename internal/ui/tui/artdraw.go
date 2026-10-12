// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
)

// drawArtTile draws a cover over its placeholder, from the tile's top left corner and cut to
// the area. Half-block cells draw the upper half block, its upper pixel's color as the
// foreground and its lower pixel's as the background. A kitty graphics image draws its
// placeholders, in the color that names the image, over the placeholder's background, so the
// terminal shows the part of the image each cell names. A nil tile draws nothing, so the
// placeholder stays.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the tile goes, which may be smaller than the tile.
//   - tile: the cover, or nil.
func drawArtTile(cv *canvas.Canvas, area *rect, tile *artTile) {
	switch {
	case tile == nil:
	case tile.image != 0:
		drawPlaceholders(cv, area, tile)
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
func drawCells(cv *canvas.Canvas, area *rect, cells [][]art.Cell) {
	for row, line := range cells[:min(area.height, len(cells))] {
		for col, cell := range line[:min(area.width, len(line))] {
			pixels := canvas.Style{FG: cell.Top, BG: cell.Bottom, Bold: false, Italic: false, Underline: false}

			cv.Text(area.col+col, area.row+row, art.HalfBlock, pixels, 1)
		}
	}
}

// drawPlaceholders draws the placeholders of a kitty graphics image over the tile's cells, cut
// to the area, each naming its row and column in the image.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the tile goes.
//   - tile: the cover, an image.
func drawPlaceholders(cv *canvas.Canvas, area *rect, tile *artTile) {
	for row := range min(area.height, tile.size.rows) {
		for col := range min(area.width, tile.size.cols) {
			at := cv.StyleAt(area.col+col, area.row+row)
			ink := canvas.Style{FG: tile.ink, BG: at.BG, Bold: false, Italic: false, Underline: false}

			cv.Text(area.col+col, area.row+row, graphics.Placeholder(row, col), ink, 1)
		}
	}
}
