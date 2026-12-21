// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import "slices"

// Picture is a picture the terminal draws over a rectangle of cells, outside the grid of text, such
// as a sixel image, with a tag that says what it draws.
type Picture struct {
	// Tag says what the picture draws, which the canvas keeps without reading.
	Tag any
	// Col is the left column.
	Col int
	// Row is the top row.
	Row int
	// Width is the width in cells.
	Width int
	// Height is the height in cells.
	Height int
}

// placed is a picture with the cells under it as they were when it was placed.
type placed struct {
	// under holds the cells under the picture row by row.
	under []cell
	// picture is what the terminal draws over the cells.
	picture Picture
}

// Picture records a picture over a rectangle, with the cells under it as they are now. The
// rectangle must lie wholly on the canvas, or nothing is recorded.
//
// Parameters:
//   - x: the left column.
//   - y: the top row.
//   - w: the width in cells.
//   - h: the height in cells.
//   - tag: what the picture draws.
func (c *Canvas) Picture(x, y, w, h int, tag any) {
	if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > c.width || y+h > c.height {
		return
	}

	pic := Picture{Tag: tag, Col: x, Row: y, Width: w, Height: h}

	c.pictures = append(c.pictures, placed{under: c.region(&pic), picture: pic})
}

// Pictures returns the pictures whose cells nothing drew over after they were placed, in the order
// they were placed. A picture that something covers, such as a dialog, is left out. Then it is not
// drawn over what covers it.
//
// Returns:
//   - []Picture: the pictures.
func (c *Canvas) Pictures() []Picture {
	var shown []Picture

	for _, p := range c.pictures {
		if slices.Equal(p.under, c.region(&p.picture)) {
			shown = append(shown, p.picture)
		}
	}

	return shown
}

// region returns a copy of the cells under a picture row by row.
//
// Parameters:
//   - pic: the picture, wholly on the canvas.
//
// Returns:
//   - []cell: the cells.
func (c *Canvas) region(pic *Picture) []cell {
	cells := make([]cell, 0, pic.Width*pic.Height)

	for row := pic.Row; row < pic.Row+pic.Height; row++ {
		start := row*c.width + pic.Col

		cells = append(cells, c.cells[start:start+pic.Width]...)
	}

	return cells
}
