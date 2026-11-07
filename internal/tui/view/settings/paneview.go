// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// paneLook is where the cursor of a section's pane is, as it is drawn.
type paneLook struct {
	// cursor is the line under the cursor, or -1 while the section list has focus.
	cursor int
	// button is the button in focus on the cursor's line.
	button int
}

// paneSpot is where one line sits among the lines the cursor stops on.
type paneSpot struct {
	// stop is the line's place among the lines the cursor stops on.
	stop int
	// button is the button in focus while the cursor is on the line.
	button int
	// cursor reports whether the cursor is on the line.
	cursor bool
}

// drawPane draws the lines of a section's pane, one per row. It scrolls them so the line under
// the cursor and the line below it show. Each line the cursor stops on takes clicks, and so do
// its pills, arrows and buttons.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: where the lines go.
//   - lines: the section's lines.
//   - look: where the cursor is.
//   - pal: the styles to draw with.
func drawPane(cv *canvas.Canvas, pane *layout.Rect, lines []paneLine, look *paneLook, pal *style.Palette) {
	offset := 0
	if look.cursor+style.BorderCells > pane.Height {
		offset = min(look.cursor+style.BorderCells-pane.Height, max(len(lines)-pane.Height, 0))
	}

	stop := 0

	var (
		open     *pickerMenu
		openLine layout.Rect
	)

	for i := range lines {
		row := pane.Row + i - offset
		if i >= offset && row < pane.Row+pane.Height {
			line := layout.Rect{Col: pane.Col, Row: row, Width: pane.Width, Height: 1}
			drawPaneLine(cv, &line, &lines[i], &paneSpot{stop: stop, cursor: i == look.cursor, button: look.button},
				pal)

			if lines[i].value.menu != nil {
				open, openLine = lines[i].value.menu, line
			}
		}

		if lines[i].act != nil {
			stop++
		}
	}

	if open != nil {
		drawPickerMenu(cv, pane, &openLine, open, pal)
	}
}

// drawPaneLine draws one line of a section's pane. The cursor's line takes the selection colors
// across the pane, with its label in bold. Its pills, arrows and buttons keep their own fills.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - pl: the line.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
func drawPaneLine(cv *canvas.Canvas, line *layout.Rect, pl *paneLine, spot *paneSpot, pal *style.Palette) {
	if spot.cursor {
		cv.Fill(line.Col, line.Row, line.Width, 1, pal.Cursor)
	}

	if pl.act != nil {
		cv.Mark(line.Col, line.Row, line.Width, 1, LineZone{Stop: spot.stop})
	}

	switch pl.kind {
	case paneRule:
		style.DrawRule(cv, line.Col, line.Row, line.Width, pal.Border)
	case paneHint:
		cv.Text(line.Col, line.Row, canvas.Fit(pl.label, line.Width), pal.Dim, line.Width)
	case paneTitle, paneRow:
		drawPaneRow(cv, line, pl, spot, pal)
	case paneItem:
		drawPaneItem(cv, line, pl, spot, pal)
	case panePath:
		cv.Text(line.Col, line.Row, canvas.Fit(pl.label, pathInset-1), pal.Muted, -1)
		cv.Text(line.Col+pathInset, line.Row, canvas.Fit(pl.value.text, max(line.Width-pathInset, 0)), pal.Text, -1)
	case paneBlank:
		// A blank row draws nothing.
	default:
		// Every kind of line is listed above.
	}
}

// drawPaneRow draws a row or the title: its value at the right, and its label at the left, cut
// short of the value. The title's label is bold, and so is the cursor's.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - pl: the line.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
func drawPaneRow(cv *canvas.Canvas, line *layout.Rect, pl *paneLine, spot *paneSpot, pal *style.Palette) {
	label := pal.Text

	switch {
	case spot.cursor:
		label = pal.CursorBold
	case pl.kind == paneTitle:
		label = pal.Title
	default:
		// A row away from the cursor shows its label in the body text.
	}

	start := drawPaneValue(cv, line, &pl.value, spot, pal)
	cv.Text(line.Col, line.Row, canvas.Fit(pl.label, max(start-line.Col-1, 0)), label, -1)
}

// drawPaneItem draws a row of a list: its first column in from the pane's edge, its other
// columns at their places, and its value at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - pl: the line.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
func drawPaneItem(cv *canvas.Canvas, line *layout.Rect, pl *paneLine, spot *paneSpot, pal *style.Palette) {
	end := drawPaneValue(cv, line, &pl.value, spot, pal)

	columns := append([]paneCell{{text: pl.label, at: itemInset, tone: theme.Text}}, pl.cells...)
	for i, cell := range columns {
		limit := end - 1
		if i+1 < len(columns) {
			limit = line.Col + columns[i+1].at - 1
		}

		paint := pal.Style(cell.tone, theme.Background, false)

		switch {
		case spot.cursor && i == 0:
			paint = pal.CursorBold
		case spot.cursor:
			paint = pal.Cursor
		default:
			// Away from the cursor, each column keeps its own color.
		}

		col := line.Col + cell.at
		cv.Text(col, line.Row, canvas.Fit(cell.text, max(limit-col, 0)), paint, -1)
	}
}

// drawPaneValue draws what a line shows at the right of the pane, ending at its last column.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - value: the value.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the value takes, or the column after the row when it shows
//     nothing.
func drawPaneValue(cv *canvas.Canvas, line *layout.Rect, value *paneValue, spot *paneSpot, pal *style.Palette) int {
	end := line.Col + line.Width

	switch value.kind {
	case valueText:
		return drawStatusText(cv, end, line.Row, value, spot, pal)
	case valuePills:
		return drawPills(cv, end, line.Row, value, spot.stop, pal)
	case valueStepper:
		return drawStepper(cv, end, line.Row, value.text, spot.stop, pal)
	case valueButtons, valueStatus, valueCursorButton:
		return drawButtonsValue(cv, line, value, spot, pal)
	case valueField:
		return drawField(cv, end, line.Row, value, pal)
	case valuePicker:
		return drawPicker(cv, end, line.Row, value, spot.stop, pal)
	case valueNone:
		return end
	default:
		return end
	}
}

// drawButtonsValue draws a value of buttons at the right of a row: the buttons, a status and
// its button, or one button on the cursor's row alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - value: the value.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the value takes, or the column after the row when it shows
//     nothing.
func drawButtonsValue(cv *canvas.Canvas, line *layout.Rect, value *paneValue, spot *paneSpot, pal *style.Palette) int {
	end := line.Col + line.Width

	switch {
	case value.kind == valueCursorButton && !spot.cursor:
		return end
	case value.kind == valueStatus:
		start := drawPaneButtons(cv, end, line.Row, value.buttons, spot, pal)

		return drawStatusText(cv, start-paneButtonGap, line.Row, value, spot, pal)
	default:
		return drawPaneButtons(cv, end, line.Row, value.buttons, spot, pal)
	}
}

// drawPaneButtons draws buttons ending before a column, with 2 blank cells between them.
// Each takes clicks. While the cursor is on a line of several buttons, the one in focus
// underlines its label.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the last button.
//   - row: the row.
//   - labels: the buttons' labels.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the buttons take.
func drawPaneButtons(cv *canvas.Canvas, end, row int, labels []string, spot *paneSpot, pal *style.Palette) int {
	segments := make([]style.Segment, 0, len(labels))

	for i, label := range labels {
		paint := pal.Style(theme.Text, theme.SurfaceAlt, false)

		paint.Underline = spot.cursor && len(labels) > 1 && i == spot.button

		segments = append(segments, style.Segment{Style: paint, Text: label})
	}

	width := paneButtonGap * max(len(segments)-1, 0)
	for _, seg := range segments {
		width += form.ButtonWidth(seg.Text)
	}

	col := end - width
	start := col
	pad := pal.Style(theme.Text, theme.SurfaceAlt, false)

	for i, seg := range segments {
		cv.Text(col, row, " ", pad, 1)

		written := cv.Text(col+1, row, seg.Text, seg.Style, -1)
		cv.Text(col+1+written, row, " ", pad, 1)
		cv.Mark(col, row, written+style.BorderCells, 1, ButtonZone{Stop: spot.stop, Button: i})

		col += written + style.BorderCells + paneButtonGap
	}

	return start
}

// drawPills draws the pills of a choice ending before a column, the chosen one on the accent.
// Each takes clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the last pill.
//   - row: the row.
//   - value: the choice.
//   - stop: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the pills take.
func drawPills(cv *canvas.Canvas, end, row int, value *paneValue, stop int, pal *style.Palette) int {
	pills := make([]style.Segment, 0, len(value.pills))

	for i, label := range value.pills {
		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if i == value.chosen {
			paint = pal.Style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + label + " "})
	}

	cols := style.DrawRightAligned(cv, end, row, style.PillGap, pills)

	for i := range pills {
		cv.Mark(cols[i], row, canvas.Width(pills[i].Text), 1, PillZone{Stop: stop, Pill: i})
	}

	if len(cols) == 0 {
		return end
	}

	return cols[0]
}

// drawStatusText draws a status ending before a column: its mark in its color, then its text.
// On the cursor's line both take the selection colors.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the text.
//   - row: the row.
//   - value: the status.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the status takes.
func drawStatusText(cv *canvas.Canvas, end, row int, value *paneValue, spot *paneSpot, pal *style.Palette) int {
	text := value.text
	if value.mark != "" {
		text = " " + text
	}

	mark, paint := pal.Style(value.markTone, theme.Background, false), pal.Style(value.tone, theme.Background, false)
	if spot.cursor {
		mark, paint = pal.Cursor, pal.Cursor
	}

	start := end - canvas.Width(value.mark) - canvas.Width(text)

	cv.Text(start, row, value.mark, mark, -1)
	cv.Text(start+canvas.Width(value.mark), row, text, paint, -1)

	return start
}

// drawStepper draws a stepper ending before a column: its value between the arrows that change
// it, on the alternate surface. Each arrow takes clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the stepper.
//   - row: the row.
//   - text: the value.
//   - stop: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the stepper takes.
func drawStepper(cv *canvas.Canvas, end, row int, text string, stop int, pal *style.Palette) int {
	arrow, shown := pal.Style(theme.TextMuted, theme.SurfaceAlt, false), pal.Style(theme.Text, theme.SurfaceAlt, false)

	cols := style.DrawRightAligned(cv, end, row, 0, []style.Segment{
		{Style: shown, Text: " "},
		{Style: arrow, Text: style.GlyphStepDown},
		{Style: shown, Text: " " + text + " "},
		{Style: arrow, Text: style.GlyphStepUp},
		{Style: shown, Text: " "},
	})

	cv.Mark(cols[0], row, style.BorderCells, 1, StepZone{Stop: stop, By: -1})
	cv.Mark(cols[3], row, style.BorderCells, 1, StepZone{Stop: stop, By: 1})

	return cols[0]
}
