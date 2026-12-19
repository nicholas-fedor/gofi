// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import "github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"

// Paste copies the left columns of a source canvas onto the canvas, with the source's top left
// cell at a cell of the canvas. A wide grapheme the cut splits becomes a space. The zones of the
// source canvas move with the copied columns, cut to them, and so does a caret in them. Cells
// outside the canvas are ignored.
//
// Parameters:
//   - src: the canvas to copy from.
//   - col: the column of the canvas that takes the source's first column.
//   - row: the row of the canvas that takes the source's first row.
//   - width: how many of the source's columns to copy, from its left edge.
func (c *Canvas) Paste(src *Canvas, col, row, width int) {
	width = min(width, src.width)

	for down := range src.height {
		for across := range width {
			at := down*src.width + across
			value := src.cells[at]

			// The last copied cell starts a wide grapheme whose other half is not copied.
			if across == width-1 && across+1 < src.width && src.cells[at+1].text == "" {
				value = cell{text: " ", style: value.style}
			}

			c.put(col+across, row+down, value)
		}
	}

	for _, zone := range src.zones {
		if right := min(zone.Cells.Col+zone.Cells.Width, width); right > zone.Cells.Col {
			zone.Cells = layout.Rect{
				Col: col + zone.Cells.Col, Row: row + zone.Cells.Row, Width: right - zone.Cells.Col,
				Height: zone.Cells.Height,
			}
			c.add(zone)
		}
	}

	if src.careted && src.caret.Col < width {
		c.PlaceCaret(col+src.caret.Col, row+src.caret.Row)
	}
}

// PasteRows copies rows of a source canvas onto the canvas and closes up the rows it leaves out.
// The copied rows are placed one below another from a starting row, in the order they are
// listed. Each covers a span of columns, at the same columns as in the source canvas. The zones
// of the source canvas that lie in the copied rows move with them, clipped to the columns. A
// zone loses the rows left out of it. A caret in the copied cells moves with them. Cells outside
// the canvas are ignored.
//
// Parameters:
//   - src: the canvas to copy from, as wide as this one.
//   - rows: the rows of the source canvas to copy, top down, each once.
//   - col: the first column to copy.
//   - width: how many columns to copy.
//   - at: the row the first copied row is placed on.
func (c *Canvas) PasteRows(src *Canvas, rows []int, col, width, at int) {
	left, right := max(col, 0), min(col+width, src.width, c.width)
	landing := make(map[int]int, len(rows))

	for i, row := range rows {
		if row < 0 || row >= src.height {
			continue
		}

		landing[row] = at + i

		for x := left; x < right; x++ {
			c.put(x, at+i, src.cells[row*src.width+x])
		}
	}

	for _, zone := range src.zones {
		first, count := landed(zone.Cells, landing)

		zoneLeft, zoneRight := max(zone.Cells.Col, left), min(zone.Cells.Col+zone.Cells.Width, right)
		if count > 0 && zoneLeft < zoneRight {
			zone.Cells = layout.Rect{Col: zoneLeft, Row: first, Width: zoneRight - zoneLeft, Height: count}
			c.add(zone)
		}
	}

	c.landCaret(src, left, right, landing)
}

// landCaret places the caret of a source canvas whose rows are copied onto the canvas, when it lies
// in a copied row and column.
//
// Parameters:
//   - src: the canvas the rows are copied from.
//   - left: the first copied column.
//   - right: the column past the last copied one.
//   - landing: the row each copied row is placed on, by its row in the source canvas.
func (c *Canvas) landCaret(src *Canvas, left, right int, landing map[int]int) {
	if dst, ok := landing[src.caret.Row]; ok && src.careted && src.caret.Col >= left && src.caret.Col < right {
		c.PlaceCaret(src.caret.Col, dst)
	}
}

// landed returns where the copied rows of a zone are placed: the row of the first of them and
// how many there are. They are placed one below another, since the rows are copied top down.
//
// Parameters:
//   - cells: the zone's rectangle in the source canvas.
//   - landing: the row each copied row is placed on, by its row in the source canvas.
//
// Returns:
//   - first: the row the zone's first copied row is placed on, or -1 when none is copied.
//   - count: how many of the zone's rows are copied.
//
//nolint:nonamedreturns // Same-type returns need names.
func landed(cells layout.Rect, landing map[int]int) (first, count int) {
	first = -1

	for row := cells.Row; row < cells.Row+cells.Height; row++ {
		if dst, ok := landing[row]; ok {
			if first < 0 {
				first = dst
			}

			count++
		}
	}

	return first, count
}
