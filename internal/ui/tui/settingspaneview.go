// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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

// drawPane draws the lines of a section's pane, one per row, scrolled so the line under the
// cursor and the line below it show. Each line the cursor stops on takes clicks, and so do its
// pills, arrows and buttons.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: where the lines go.
//   - lines: the section's lines.
//   - look: where the cursor is.
//   - pal: the styles to draw with.
func drawPane(cv *canvas.Canvas, pane *rect, lines []paneLine, look *paneLook, pal *palette) {
	offset := 0
	if look.cursor+borderCells > pane.height {
		offset = min(look.cursor+borderCells-pane.height, max(len(lines)-pane.height, 0))
	}

	stop := 0

	for i := range lines {
		row := pane.row + i - offset
		if i >= offset && row < pane.row+pane.height {
			line := rect{col: pane.col, row: row, width: pane.width, height: 1}
			drawPaneLine(cv, &line, &lines[i], &paneSpot{stop: stop, cursor: i == look.cursor, button: look.button},
				pal)
		}

		if lines[i].act != nil {
			stop++
		}
	}
}

// drawPaneLine draws one line of a section's pane. The cursor's line takes the selection
// colors across the pane, with its label in bold, and its pills, arrows and buttons keep their
// own fills.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: the row.
//   - pl: the line.
//   - spot: where the line sits among the lines the cursor stops on.
//   - pal: the styles to draw with.
func drawPaneLine(cv *canvas.Canvas, line *rect, pl *paneLine, spot *paneSpot, pal *palette) {
	if spot.cursor {
		cv.Fill(line.col, line.row, line.width, 1, pal.cursor)
	}

	if pl.act != nil {
		cv.Mark(line.col, line.row, line.width, 1, settingsLineZone{stop: spot.stop})
	}

	switch pl.kind {
	case paneRule:
		drawRule(cv, line.col, line.row, line.width, pal.border)
	case paneHint:
		cv.Text(line.col, line.row, canvas.Fit(pl.label, line.width), pal.dim, line.width)
	case paneTitle, paneRow:
		drawPaneRow(cv, line, pl, spot, pal)
	case paneItem:
		drawPaneItem(cv, line, pl, spot, pal)
	case panePath:
		cv.Text(line.col, line.row, canvas.Fit(pl.label, pathInset-1), pal.muted, -1)
		cv.Text(line.col+pathInset, line.row, canvas.Fit(pl.value.text, max(line.width-pathInset, 0)), pal.text, -1)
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
func drawPaneRow(cv *canvas.Canvas, line *rect, pl *paneLine, spot *paneSpot, pal *palette) {
	label := pal.text

	switch {
	case spot.cursor:
		label = pal.cursorBold
	case pl.kind == paneTitle:
		label = pal.title
	default:
		// A row away from the cursor shows its label in the body text.
	}

	start := drawPaneValue(cv, line, &pl.value, spot, pal)
	cv.Text(line.col, line.row, canvas.Fit(pl.label, max(start-line.col-1, 0)), label, -1)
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
func drawPaneItem(cv *canvas.Canvas, line *rect, pl *paneLine, spot *paneSpot, pal *palette) {
	end := drawPaneValue(cv, line, &pl.value, spot, pal)

	columns := append([]paneCell{{text: pl.label, at: itemInset, tone: theme.Text}}, pl.cells...)
	for i, cell := range columns {
		limit := end - 1
		if i+1 < len(columns) {
			limit = line.col + columns[i+1].at - 1
		}

		style := pal.style(cell.tone, theme.Background, false)

		switch {
		case spot.cursor && i == 0:
			style = pal.cursorBold
		case spot.cursor:
			style = pal.cursor
		default:
			// Away from the cursor, each column keeps its own color.
		}

		col := line.col + cell.at
		cv.Text(col, line.row, canvas.Fit(cell.text, max(limit-col, 0)), style, -1)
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
func drawPaneValue(cv *canvas.Canvas, line *rect, value *paneValue, spot *paneSpot, pal *palette) int {
	end := line.col + line.width

	switch value.kind {
	case valueText:
		return drawStatusText(cv, end, line.row, value, spot, pal)
	case valuePills:
		return drawPills(cv, end, line.row, value, spot.stop, pal)
	case valueStepper:
		return drawStepper(cv, end, line.row, value.text, spot.stop, pal)
	case valueButtons:
		return drawPaneButtons(cv, end, line.row, value.buttons, spot, pal)
	case valueStatus:
		start := drawPaneButtons(cv, end, line.row, value.buttons, spot, pal)

		return drawStatusText(cv, start-paneButtonGap, line.row, value, spot, pal)
	case valueCursorButton:
		if !spot.cursor {
			return end
		}

		return drawPaneButtons(cv, end, line.row, value.buttons, spot, pal)
	case valueNone:
		return end
	default:
		return end
	}
}

// drawPaneButtons draws buttons ending before a column, with paneButtonGap cells between them.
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
func drawPaneButtons(cv *canvas.Canvas, end, row int, labels []string, spot *paneSpot, pal *palette) int {
	segments := make([]segment, 0, len(labels))

	for i, label := range labels {
		style := pal.style(theme.Text, theme.SurfaceAlt, false)

		style.Underline = spot.cursor && len(labels) > 1 && i == spot.button

		segments = append(segments, segment{style: style, text: label})
	}

	width := paneButtonGap * max(len(segments)-1, 0)
	for _, seg := range segments {
		width += buttonWidth(seg.text)
	}

	col := end - width
	start := col
	pad := pal.style(theme.Text, theme.SurfaceAlt, false)

	for i, seg := range segments {
		cv.Text(col, row, " ", pad, 1)

		written := cv.Text(col+1, row, seg.text, seg.style, -1)
		cv.Text(col+1+written, row, " ", pad, 1)
		cv.Mark(col, row, written+borderCells, 1, settingsButtonZone{stop: spot.stop, button: i})

		col += written + borderCells + paneButtonGap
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
func drawPills(cv *canvas.Canvas, end, row int, value *paneValue, stop int, pal *palette) int {
	pills := make([]segment, 0, len(value.pills))

	for i, label := range value.pills {
		style := pal.style(theme.TextMuted, theme.SurfaceAlt, false)
		if i == value.chosen {
			style = pal.style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, segment{style: style, text: " " + label + " "})
	}

	cols := drawRightAligned(cv, end, row, pillGap, pills)

	for i := range pills {
		cv.Mark(cols[i], row, canvas.Width(pills[i].text), 1, settingsPillZone{stop: stop, pill: i})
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
func drawStatusText(cv *canvas.Canvas, end, row int, value *paneValue, spot *paneSpot, pal *palette) int {
	text := value.text
	if value.mark != "" {
		text = " " + text
	}

	mark, style := pal.style(value.markTone, theme.Background, false), pal.style(value.tone, theme.Background, false)
	if spot.cursor {
		mark, style = pal.cursor, pal.cursor
	}

	start := end - canvas.Width(value.mark) - canvas.Width(text)

	cv.Text(start, row, value.mark, mark, -1)
	cv.Text(start+canvas.Width(value.mark), row, text, style, -1)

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
func drawStepper(cv *canvas.Canvas, end, row int, text string, stop int, pal *palette) int {
	arrow, shown := pal.style(theme.TextMuted, theme.SurfaceAlt, false), pal.style(theme.Text, theme.SurfaceAlt, false)

	cols := drawRightAligned(cv, end, row, 0, []segment{
		{style: shown, text: " "},
		{style: arrow, text: glyphStepDown},
		{style: shown, text: " " + text + " "},
		{style: arrow, text: glyphStepUp},
		{style: shown, text: " "},
	})

	cv.Mark(cols[0], row, borderCells, 1, settingsStepZone{stop: stop, by: -1})
	cv.Mark(cols[3], row, borderCells, 1, settingsStepZone{stop: stop, by: 1})

	return cols[0]
}
