// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import "github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"

// Widths of the choices and swatches the Settings view and the theme editor draw, from their
// boards.
const (
	// PillGap is the blank cells between two pills of a choice, such as Auto, Dark and Light.
	PillGap = 1
	// SwatchCells is the width of one swatch of a theme's color.
	SwatchCells = 2
)

// DrawRightAligned draws segments in a row that ends before a column, with gap blank cells
// between them. The cells of the gaps keep the row's styles.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the last segment.
//   - row: the row.
//   - gap: the blank cells between two segments.
//   - segments: the segments, from left to right.
//
// Returns:
//   - []int: the first column of each segment.
func DrawRightAligned(cv *canvas.Canvas, end, row, gap int, segments []Segment) []int {
	width := gap * (len(segments) - 1)
	for _, seg := range segments {
		width += canvas.Width(seg.Text)
	}

	col := end - width
	cols := make([]int, 0, len(segments))

	for _, seg := range segments {
		cols = append(cols, col)

		col += cv.Text(col, row, seg.Text, seg.Style, -1) + gap
	}

	return cols
}
