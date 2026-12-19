// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

// Caret is the cell that text typed into the input in focus goes to, which the terminal's cursor
// marks.
type Caret struct {
	// Col is the caret's column.
	Col int
	// Row is the caret's row.
	Row int
}

// PlaceCaret puts the caret on a cell, where the terminal's cursor shows once the frame is drawn.
// A canvas has one caret, the last one placed. Drawing over its cell takes it away, and so
// does restyling the whole canvas, as an overlay that dims the screen behind it does. A cell
// outside the canvas places none.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
func (c *Canvas) PlaceCaret(col, row int) {
	if col < 0 || col >= c.width || row < 0 || row >= c.height {
		return
	}

	c.caret, c.careted = Caret{Col: col, Row: row}, true
}

// Caret returns where the caret is.
//
// Returns:
//   - Caret: the caret's cell.
//   - bool: false when no caret is placed.
func (c *Canvas) Caret() (Caret, bool) {
	return c.caret, c.careted
}

// DropCaret takes the caret away, as from an input that something drawn over the canvas takes
// the keys from.
func (c *Canvas) DropCaret() {
	c.careted = false
}

// cover takes the caret away when it lies in an area that is drawn over.
//
// Parameters:
//   - left: the area's first column.
//   - top: the area's first row.
//   - right: the column past the area's last.
//   - bottom: the row past the area's last.
func (c *Canvas) cover(left, top, right, bottom int) {
	if c.careted && c.caret.Col >= left && c.caret.Col < right && c.caret.Row >= top && c.caret.Row < bottom {
		c.careted = false
	}
}
