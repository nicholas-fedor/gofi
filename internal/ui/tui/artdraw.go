// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// drawArtTile draws a cover over its placeholder, from the tile's top left corner and cut to
// the area: each cell the upper half block, its upper pixel's color as the foreground and its
// lower pixel's as the background. A nil tile draws nothing, so the placeholder stays.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the tile goes, which may be smaller than the tile.
//   - tile: the cover's cells, or nil.
func drawArtTile(cv *canvas.Canvas, area *rect, tile artTile) {
	for row, cells := range tile[:min(area.height, len(tile))] {
		for col, cell := range cells[:min(area.width, len(cells))] {
			pixels := canvas.Style{FG: cell.Top, BG: cell.Bottom, Bold: false, Italic: false, Underline: false}

			cv.Text(area.col+col, area.row+row, art.HalfBlock, pixels, 1)
		}
	}
}
