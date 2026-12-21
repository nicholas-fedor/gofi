// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// The shimmer that moves across the bars of rows that load.
const (
	// shimmerPeriod is how long the band takes to cross the bars.
	shimmerPeriod = 1400 * time.Millisecond
	// shimmerBand is how many cells wide the band is.
	shimmerBand = 8
	// variedBars is how many of a row's first values take a varied share of their columns.
	variedBars = 2
)

// barShares are the shares of their columns the bars of a row's first two values take, with one
// entry for each row. The bars then vary as the values to come do.
var barShares = [...]float64{0.7, 0.5, 0.85, 0.6, 0.75, 0.55, 0.8}

// DrawBars draws a row that loads as bars.
//
// Those are blank cells on surface-alt where its values will show. The bars of the first two values
// take a share of their columns that varies from row to row, and the shorter columns after them
// fill. While motion is on, a band of the border color moves across the bars every 1.4 s.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - columns: the columns of the row's values from left to right.
//   - pal: the styles to draw with.
func DrawBars(cv *canvas.Canvas, row int, columns []Column, pal *style.Palette) {
	if len(columns) == 0 {
		return
	}

	bar := pal.Style(theme.Text, theme.SurfaceAlt, false)
	lit := pal.Style(theme.Text, theme.Border, false)

	left := columns[0].Col
	last := columns[len(columns)-1]
	right := last.Col + last.Width

	phase, moving := cv.Phase(shimmerPeriod)
	band := left - shimmerBand + int(phase*float64(right-left+shimmerBand))

	for i, col := range columns {
		width := col.Width
		if i < variedBars {
			width = max(int(float64(col.Width)*barShares[(row+3*i)%len(barShares)]), 1)
		}

		start := col.Col
		if col.AlignRight {
			start += col.Width - width
		}

		cv.Fill(start, row, width, 1, bar)

		if from, to := max(start, band), min(start+width, band+shimmerBand); moving && to > from {
			cv.Fill(from, row, to-from, 1, lit)
		}
	}
}
