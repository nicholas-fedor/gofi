// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Look is where the cursor of a section's pane is.
type Look struct {
	// Cursor is the line under the cursor, or -1 while the section list has focus.
	Cursor int
	// Button is the button in focus on the cursor's line.
	Button int
}

// paneSpot is the place of one line among the lines the cursor stops on.
type paneSpot struct {
	// stop is the line's place among the lines the cursor stops on.
	stop int
	// button is the button in focus while the cursor is on the line.
	button int
	// cursor reports whether the cursor is on the line.
	cursor bool
}

// Draw draws the lines of a section's pane, one per row.
//
// It scrolls them so the line under the cursor and the line below it show. Each line the cursor
// stops on takes clicks, and so do its pills, arrows, and buttons.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: where the lines go.
//   - lines: the section's lines.
//   - look: where the cursor is.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, pane *layout.Rect, lines []Line, look *Look, pal *style.Palette) {
	offset := 0
	if look.Cursor+style.BorderCells > pane.Height {
		offset = min(look.Cursor+style.BorderCells-pane.Height, max(len(lines)-pane.Height, 0))
	}

	stop := 0

	var (
		open     *PickerMenu
		openLine layout.Rect
	)

	for i := range lines {
		row := pane.Row + i - offset
		if i >= offset && row < pane.Row+pane.Height {
			line := layout.Rect{Col: pane.Col, Row: row, Width: pane.Width, Height: 1}
			drawPaneLine(cv, &line, &lines[i], &paneSpot{stop: stop, cursor: i == look.Cursor, button: look.Button},
				pal)

			if lines[i].Value.Menu != nil {
				open, openLine = lines[i].Value.Menu, line
			}
		}

		if lines[i].Act != nil {
			stop++
		}
	}

	if open != nil {
		drawPickerMenu(cv, pane, &openLine, open, pal)
	}
}

// drawPaneLine draws one line of a section's pane. The cursor's line takes the selection colors
// across the pane, with its label in bold. Its pills, arrows, and buttons are drawn on the fills
// they have on any line.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - pl: the line.
//   - spot: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
func drawPaneLine(cv *canvas.Canvas, line *layout.Rect, pl *Line, spot *paneSpot, pal *style.Palette) {
	if spot.cursor {
		cv.Fill(line.Col, line.Row, line.Width, 1, pal.Cursor)
	}

	if pl.Act != nil {
		cv.MarkHover(line.Col, line.Row, line.Width, 1, LineZone{Stop: spot.stop})
	}

	switch pl.kind {
	case lineRule:
		style.DrawRule(cv, line.Col, line.Row, line.Width, pal.Border)
	case lineHint:
		cv.Text(line.Col, line.Row, canvas.Fit(pl.Label, line.Width), pal.Dim, line.Width)
	case lineTitle, lineRow:
		drawPaneRow(cv, line, pl, spot, pal)
	case lineItem:
		drawPaneItem(cv, line, pl, spot, pal)
	case linePath:
		cv.Text(line.Col, line.Row, canvas.Fit(pl.Label, pathInset-1), pal.Muted, -1)
		cv.Text(line.Col+pathInset, line.Row, canvas.Fit(pl.Value.Text, max(line.Width-pathInset, 0)), pal.Text, -1)
	case lineBlank:
		// A blank row draws nothing.
	default:
		// Every kind of line is listed above.
	}
}

// drawPaneRow draws a row or the title with its value at the right and its label at the left, cut
// short of the value. The title's label is bold, and so is the cursor's.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - pl: the line.
//   - spot: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
func drawPaneRow(cv *canvas.Canvas, line *layout.Rect, pl *Line, spot *paneSpot, pal *style.Palette) {
	label := pal.Text

	switch {
	case spot.cursor:
		label = pal.CursorBold
	case pl.kind == lineTitle:
		label = pal.Title
	default:
		// A row away from the cursor shows its label in the body text.
	}

	start := drawPaneValue(cv, line, &pl.Value, spot, pal)
	cv.Text(line.Col, line.Row, canvas.Fit(pl.Label, max(start-line.Col-1, 0)), label, -1)
}

// drawPaneItem draws a row of a list. Its first column is in from the pane's edge, its other
// columns are at their places, and its value is at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - pl: the line.
//   - spot: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
func drawPaneItem(cv *canvas.Canvas, line *layout.Rect, pl *Line, spot *paneSpot, pal *style.Palette) {
	end := drawPaneValue(cv, line, &pl.Value, spot, pal)

	columns := append([]Cell{{Text: pl.Label, At: itemInset, Tone: theme.Text}}, pl.Cells...)
	for i, cell := range columns {
		limit := end - 1
		if i+1 < len(columns) {
			limit = line.Col + columns[i+1].At - 1
		}

		paint := pal.Style(cell.Tone, theme.Background, false)

		switch {
		case spot.cursor && i == 0:
			paint = pal.CursorBold
		case spot.cursor:
			paint = pal.Cursor
		default:
			// Away from the cursor, each column shows in its tone.
		}

		col := line.Col + cell.At
		cv.Text(col, line.Row, canvas.Fit(cell.Text, max(limit-col, 0)), paint, -1)
	}
}

// drawPaneValue draws what a line shows at the right of the pane, ending at its last column.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - value: the value.
//   - spot: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the value takes, or the column after the row when it shows nothing.
func drawPaneValue(cv *canvas.Canvas, line *layout.Rect, value *Value, spot *paneSpot, pal *style.Palette) int {
	end := line.Col + line.Width

	switch value.Kind {
	case ValueText:
		return drawStatusText(cv, end, line.Row, value, spot, pal)
	case ValuePills:
		return drawPills(cv, end, line.Row, value, spot.stop, pal)
	case ValueStepper:
		return drawStepper(cv, end, line.Row, value.Text, spot.stop, pal)
	case ValueButtons, ValueStatus, ValueCursorButton:
		return drawButtonsValue(cv, line, value, spot, pal)
	case ValueField:
		return drawField(cv, end, line.Row, value, pal)
	case ValuePicker:
		return drawPicker(cv, end, line.Row, value, spot.stop, pal)
	case ValueNone:
		return end
	default:
		return end
	}
}

// drawButtonsValue draws a value of buttons at the right of a row, which is the buttons, a status
// and its button, or one button on the cursor's row alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - value: the value.
//   - spot: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the value takes, or the column after the row when it shows nothing.
func drawButtonsValue(cv *canvas.Canvas, line *layout.Rect, value *Value, spot *paneSpot, pal *style.Palette) int {
	end := line.Col + line.Width

	switch {
	case value.Kind == ValueCursorButton && !spot.cursor:
		return end
	case value.Kind == ValueStatus:
		start := drawPaneButtons(cv, end, line.Row, value.Buttons, spot, pal)

		return drawStatusText(cv, start-paneButtonGap, line.Row, value, spot, pal)
	default:
		return drawPaneButtons(cv, end, line.Row, value.Buttons, spot, pal)
	}
}

// drawPaneButtons draws buttons ending before a column, with 2 blank cells between them, each of
// which takes clicks. While the cursor is on a line of several buttons, the one in focus underlines
// its label.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the last button.
//   - row: the row.
//   - labels: the buttons' labels.
//   - spot: the line's place among the lines the cursor stops on.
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
		cv.MarkHover(col, row, written+style.BorderCells, 1, ButtonZone{Stop: spot.stop, Button: i})

		col += written + style.BorderCells + paneButtonGap
	}

	return start
}

// drawPills draws the pills of a choice ending before a column, the chosen one on the accent, each
// of which takes clicks.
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
func drawPills(cv *canvas.Canvas, end, row int, value *Value, stop int, pal *style.Palette) int {
	pills := make([]style.Segment, 0, len(value.Pills))

	for i, label := range value.Pills {
		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if i == value.Chosen {
			paint = pal.Style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + label + " "})
	}

	cols := style.DrawRightAligned(cv, end, row, style.PillGap, pills)

	for i := range pills {
		cv.MarkHover(cols[i], row, canvas.Width(pills[i].Text), 1, PillZone{Stop: stop, Pill: i})
	}

	if len(cols) == 0 {
		return end
	}

	return cols[0]
}

// drawStatusText draws a status ending before a column, with its mark in its color and then its
// text. On the cursor's line both take the selection colors.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the text.
//   - row: the row.
//   - value: the status.
//   - spot: the line's place among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column the status takes.
func drawStatusText(cv *canvas.Canvas, end, row int, value *Value, spot *paneSpot, pal *style.Palette) int {
	text := value.Text
	if value.Mark != "" {
		text = " " + text
	}

	mark, paint := pal.Style(value.MarkTone, theme.Background, false), pal.Style(value.Tone, theme.Background, false)
	if spot.cursor {
		mark, paint = pal.Cursor, pal.Cursor
	}

	start := end - canvas.Width(value.Mark) - canvas.Width(text)

	cv.Text(start, row, value.Mark, mark, -1)
	cv.Text(start+canvas.Width(value.Mark), row, text, paint, -1)

	return start
}

// drawStepper draws a stepper ending before a column. Its value is between the arrows that change
// it, on the alternate surface, and each arrow takes clicks.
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

	cv.MarkHover(cols[0], row, style.BorderCells, 1, StepZone{Stop: stop, By: -1})
	cv.MarkHover(cols[3], row, style.BorderCells, 1, StepZone{Stop: stop, By: 1})

	return cols[0]
}
