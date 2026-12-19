// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// Cut is a text a drawer cut short with "…" to fit its cells, which the frame can show in full.
type Cut struct {
	// Style is the cut text's style.
	Style Style
	// Full is the whole text.
	Full string
	// Cells are the cells the cut text takes, on one row.
	Cells layout.Rect
}

// Cuts are the cuts of one frame, in the order they were drawn.
type Cuts []Cut

// At returns the cut that takes a cell. A cut drawn later lies over those drawn before it.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
//
// Returns:
//   - Cut: the cut.
//   - bool: false when no cut takes the cell.
func (c Cuts) At(col, row int) (Cut, bool) {
	for _, cut := range slices.Backward(c) {
		if cut.Cells.Holds(col, row) {
			return cut, true
		}
	}

	return Cut{Full: "", Cells: layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, Style: Style{}}, false
}

// Cuts returns the cuts drawn on the canvas, in the order they were drawn.
//
// Returns:
//   - Cuts: a copy of the cuts.
func (c *Canvas) Cuts() Cuts {
	return slices.Clone(c.cuts)
}

// FitText draws a text cut short with "…" to a width, as [Fit] cuts it. A text it cuts is
// recorded as a [Cut], so the frame can show it in full.
//
// Parameters:
//   - col: the first column.
//   - row: the row.
//   - text: the whole text.
//   - style: the text's style.
//   - width: the most cells the text takes.
//
// Returns:
//   - int: the cells drawn.
func (c *Canvas) FitText(col, row int, text string, style Style, width int) int {
	shown := Fit(text, width)
	written := c.Text(col, row, shown, style, width)

	if shown != text && written > 0 {
		c.cuts = append(c.cuts, Cut{
			Full: text, Cells: layout.Rect{Col: col, Row: row, Width: written, Height: 1}, Style: style,
		})
	}

	return written
}
