// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

// Restyle replaces the style of every cell with what restyle returns for it and keeps the text.
// It can dim the screen behind an overlay, for example.
//
// Parameters:
//   - restyle: the new style of a cell, given its current one.
func (c *Canvas) Restyle(restyle func(Style) Style) {
	for i := range c.cells {
		c.cells[i].style = restyle(c.cells[i].style)
	}
}

// StyleAt returns the style of one cell.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
//
// Returns:
//   - Style: the style of the cell, or the zero style for a cell outside the canvas.
func (c *Canvas) StyleAt(col, row int) Style {
	if col < 0 || col >= c.width || row < 0 || row >= c.height {
		return Style{FG: nil, BG: nil, Bold: false, Italic: false, Underline: false}
	}

	return c.cells[row*c.width+col].style
}
