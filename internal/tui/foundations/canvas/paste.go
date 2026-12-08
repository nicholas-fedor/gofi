// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import "github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"

// PasteRows copies rows of a source canvas onto the canvas and closes up the rows it leaves out.
// The copied rows are placed one below another from a starting row, in the order they are
// listed. Each covers a span of columns, at the same columns as in the source canvas. The zones
// of the source canvas that lie in the copied rows move with them, clipped to the columns. A
// zone loses the rows left out of it. Cells outside the canvas are ignored.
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
			c.Mark(zoneLeft, first, zoneRight-zoneLeft, count, zone.Tag)
		}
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
