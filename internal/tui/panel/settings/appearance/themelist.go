// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// themeRowLook is how one row of the theme list is drawn.
type themeRowLook struct {
	// marker marks the theme in use, or is "" on the other rows.
	marker string
	// fill is the row's background and the style of the gaps between its swatches.
	fill canvas.Style
	// mark is the style of the marker.
	mark canvas.Style
	// name is the style of the theme's name.
	name canvas.Style
	// mode is the style of the theme's appearance.
	mode canvas.Style
}

// Theme row layout, from the 120x36 settings board.
const (
	// themeMarkInset is where a theme row's mark of the theme in use starts in the section.
	themeMarkInset = 1
	// themeNameInset is where a theme row's name starts in the section.
	themeNameInset = 3
	// themeModeInset is where a theme row's appearance starts in the section.
	themeModeInset = 24
	// swatchGap is the blank cells between two swatches.
	swatchGap = 1
	// swatchInset is the blank cells between the last swatch and the end of the section.
	swatchInset = 1
	// swatchCount is how many swatches a theme row shows.
	swatchCount = 5
	// glyphInUse marks the theme in use.
	glyphInUse = "●"
)

// drawThemeList draws the visible theme rows.
//
// The theme in use is marked and named in bold. A click on a row previews its theme, and a
// double-click keeps it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rows: where the rows go.
//   - state: the section.
//   - focus: the control of the section that has focus.
//   - pal: the styles to draw with.
func drawThemeList(cv *canvas.Canvas, rows *layout.Rect, state *State, focus appearanceFocus, pal *style.Palette) {
	kept := state.rowOf(state.kept)
	offset := state.listOffset(rows.Height)

	for i := range min(rows.Height, len(state.choices)) {
		at := offset + i

		look := themePlainLook(pal)
		if at == state.list.Cursor {
			look = themeCursorLook(focus, pal)
		}

		if at == kept {
			look.marker = glyphInUse
			look.name.Bold = true
		}

		line := layout.Rect{Col: rows.Col, Row: rows.Row + i, Width: rows.Width, Height: 1}

		drawThemeRow(cv, &line, &state.choices[at], &look)
		cv.MarkHover(line.Col, line.Row, line.Width, 1, ThemeRowZone{Index: at})
	}
}

// themeCursorLook returns how the cursor row of the theme list is drawn: in the selection
// colors while the list has focus, and on the alternate surface while the appearance choice has
// it.
//
// Parameters:
//   - focus: the control that has focus.
//   - pal: the styles to draw with.
//
// Returns:
//   - themeRowLook: the row's styles, with no marker.
func themeCursorLook(focus appearanceFocus, pal *style.Palette) themeRowLook {
	if focus == focusThemes {
		return themeRowLook{
			marker: "", fill: pal.Cursor, mark: pal.Style(theme.Accent, theme.SelectionBg, false),
			name: pal.CursorBold, mode: pal.Cursor,
		}
	}

	return themeRowLook{
		marker: "",
		fill:   pal.Style(theme.Text, theme.SurfaceAlt, false),
		mark:   pal.Style(theme.Accent, theme.SurfaceAlt, false),
		name:   pal.Style(theme.Text, theme.SurfaceAlt, true),
		mode:   pal.Style(theme.TextDim, theme.SurfaceAlt, false),
	}
}

// themePlainLook returns how a theme row away from the cursor is drawn.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - themeRowLook: the row's styles, with no marker.
func themePlainLook(pal *style.Palette) themeRowLook {
	return themeRowLook{marker: "", fill: pal.Base, mark: pal.Accent, name: pal.Text, mode: pal.Dim}
}

// drawThemeRow draws one theme row: the marker, the name, the appearance, and the theme's
// swatches at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: where the row goes.
//   - choice: the row's theme.
//   - look: the row's styles.
func drawThemeRow(cv *canvas.Canvas, line *layout.Rect, choice *themeChoice, look *themeRowLook) {
	swatches := line.Col + line.Width - swatchInset - swatchesWidth()
	name := canvas.Fit(choice.theme.Name, themeModeInset-themeNameInset-1)
	mode := canvas.Fit(choice.mode, swatches-line.Col-themeModeInset-1)

	cv.Fill(line.Col, line.Row, line.Width, 1, look.fill)
	cv.Text(line.Col+themeMarkInset, line.Row, look.marker, look.mark, 1)
	cv.Text(line.Col+themeNameInset, line.Row, name, look.name, -1)
	cv.Text(line.Col+themeModeInset, line.Row, mode, look.mode, -1)
	drawSwatches(cv, swatches, line.Row, choice.theme)
}

// swatchesWidth returns the width of a theme row's swatches and the gaps between them.
//
// Returns:
//   - int: the width in cells.
func swatchesWidth() int {
	return swatchCount*style.SwatchCells + (swatchCount-1)*swatchGap
}

// drawSwatches draws a theme's swatches as blank cells on the colors the theme picker shows it
// by, as the board draws them in its plain-text frame. The gaps keep the row's background.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column of the first swatch.
//   - row: the row.
//   - shown: the theme the swatches show.
func drawSwatches(cv *canvas.Canvas, col, row int, shown *theme.Theme) {
	swatches := shown.Swatches()

	for i := range min(len(swatches), swatchCount) {
		cv.Fill(col+i*(style.SwatchCells+swatchGap), row, style.SwatchCells, 1, canvas.Style{
			FG: nil, BG: swatches[i], Bold: false, Italic: false, Underline: false,
		})
	}
}
