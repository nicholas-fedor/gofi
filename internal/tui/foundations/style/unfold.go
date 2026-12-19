// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// DrawUnfolded draws a cut text in full over its cut and the cells after it, as the pointer
// resting on it shows it. The text keeps its color on surface-alt, with one cell of surface-alt
// after it. A text that would run past the canvas's right edge moves left to end there, and one
// wider than the canvas is cut short.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - cut: the cut text.
//   - pal: the styles to draw with.
func DrawUnfolded(cv *canvas.Canvas, cut *canvas.Cut, pal *Palette) {
	paint := cut.Style

	paint.BG = pal.Theme.Color(theme.SurfaceAlt)

	width := min(canvas.Width(cut.Full)+1, cv.Width())
	col := max(min(cut.Cells.Col, cv.Width()-width), 0)

	cv.Fill(col, cut.Cells.Row, width, 1, paint)
	cv.Text(col, cut.Cells.Row, canvas.Fit(cut.Full, width-1), paint, width-1)
}
