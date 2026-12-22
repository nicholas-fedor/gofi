// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// RowZone is an entry of the list, by its place among the entries that match the filter.
type RowZone struct {
	// At is the entry's place.
	At int
}

// FilterZone is a pill of the filter.
type FilterZone struct {
	// Filter is the pill's filter.
	Filter Filter
}

// Layout of the Log section, from its board. Rows count from the top of the section.
const (
	// listTop is the row of the first entry.
	listTop = 2
	// detailRows is how many rows the details of the entry under the cursor take, with their rule.
	detailRows = 7
	// timeCells is how many cells an entry's time takes, such as 18:48:37.
	timeCells = 8
	// markCol is where an entry's mark starts.
	markCol = timeCells + 2
	// textCol is where an entry's message starts.
	textCol = markCol + 2
	// errorGap is how many cells part an entry's message from its failure.
	errorGap = 2
)

// Copy of the Log section, from its board.
const (
	// TitleCopy names the section, in its title and in the section list.
	TitleCopy = "Log"
	// emptyCopy shows in place of the entries while none matches the filter.
	emptyCopy = "Nothing logged yet."
	// fieldSeparator goes between an entry's values in its details.
	fieldSeparator = "  "
)

// Draw draws the section in an area, with its title and the filter's pills, the entries that match
// the filter, and the details of the entry under the cursor below a rule. While the section has the
// focus, the cursor's entry shows in the selection colors.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the section's area.
//   - focused: whether the section has the focus.
//   - pal: the styles to draw with.
//
//nolint:revive // The focus decides only whether the cursor's entry shows in the selection colors.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, focused bool, pal *style.Palette) {
	cv.Text(area.Col, area.Row, TitleCopy, pal.Title, -1)
	s.drawFilter(cv, area, pal)

	list := layout.Rect{
		Col: area.Col, Row: area.Row + listTop, Width: area.Width,
		Height: max(min(s.rows, area.Height-listTop-detailRows), 1),
	}
	if !s.Shows() {
		cv.Text(list.Col, list.Row, emptyCopy, pal.Dim, list.Width)

		return
	}

	cursor := -1
	if focused {
		cursor = s.list.Cursor
	}

	s.drawEntries(cv, &list, cursor, pal)

	rule := list.Row + list.Height
	cv.Text(area.Col, rule, strings.Repeat(style.GlyphRule, area.Width), pal.Border, area.Width)

	details := layout.Rect{Col: area.Col, Row: rule + 1, Width: area.Width, Height: detailRows - 1}
	drawDetails(cv, &details, &s.shown[s.list.Cursor], pal)
}

// drawFilter draws the filter's pills ending at the area's right edge, the chosen one with the
// accent fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the section's area.
//   - pal: the styles to draw with.
func (s *State) drawFilter(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	labels := filterLabels()
	pills := make([]style.Segment, 0, len(labels))

	for i, label := range labels {
		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if Filter(i) == s.filter {
			paint = pal.Style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + label + " "})
	}

	cols := style.DrawRightAligned(cv, area.Col+area.Width, area.Row, style.PillGap, pills)
	for i := range pills {
		cv.MarkHover(cols[i], area.Row, canvas.Width(pills[i].Text), 1, FilterZone{Filter: Filter(i)})
	}
}

// drawEntries draws the entries in the list's window, each with its time, its level's mark, its
// message, and its failure.
//
// A long entry is cut short and does not unfold under the pointer, since the details show it in
// full.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - list: the list's area.
//   - cursor: the entry that shows in the selection colors, or -1 for none.
//   - pal: the styles to draw with.
func (s *State) drawEntries(cv *canvas.Canvas, list *layout.Rect, cursor int, pal *style.Palette) {
	first := paging.Scrolled(s.list.Offset, s.list.Cursor, list.Height, len(s.shown))

	for i := 0; i < list.Height && first+i < len(s.shown); i++ {
		at, row := first+i, list.Row+i
		entry := &s.shown[at]

		when, text, failure := pal.Dim, pal.Text, pal.Dim
		mark, markPaint := levelMark(entry.Level, pal)

		if at == cursor {
			cv.Fill(list.Col, row, list.Width, 1, pal.Cursor)

			when, text, failure, markPaint = pal.Cursor, pal.CursorBold, pal.Cursor, pal.Cursor
		}

		cv.Text(list.Col, row, entry.Time.Format(time.TimeOnly), when, timeCells)
		cv.Text(list.Col+markCol, row, mark, markPaint, 1)

		room := list.Width - textCol
		used := cv.Text(list.Col+textCol, row, canvas.Fit(entry.Message, room), text, room)

		if entry.Error != "" && used+errorGap < room {
			rest := room - used - errorGap
			cv.Text(list.Col+textCol+used+errorGap, row, canvas.Fit(oneLine(entry.Error), rest), failure, rest)
		}

		cv.MarkHover(list.Col, row, list.Width, 1, RowZone{At: at})
	}
}

// drawDetails draws an entry in full. Its time, level, and message come first, then its failure and
// its other values. Each is wrapped to the area's width, as far as the area has rows for them.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the details' area.
//   - entry: the entry.
//   - pal: the styles to draw with.
func drawDetails(cv *canvas.Canvas, area *layout.Rect, entry *logging.Entry, pal *style.Palette) {
	fields := make([]string, 0, len(entry.Fields))
	for _, field := range entry.Fields {
		fields = append(fields, field.Key+" "+field.Value)
	}

	heading := canvas.Wrap(entry.Time.Format(time.TimeOnly)+style.Separator+levelName(entry.Level)+
		style.Separator+entry.Message, area.Width)
	failure := canvas.Wrap(entry.Error, area.Width)
	values := canvas.Wrap(strings.Join(fields, fieldSeparator), area.Width)

	row := area.Row

	for _, part := range []struct {
		paint canvas.Style
		lines []string
	}{{pal.Muted, heading}, {pal.Text, failure}, {pal.Dim, values}} {
		for _, line := range part.lines {
			if row >= area.Row+area.Height {
				return
			}

			cv.Text(area.Col, row, line, part.paint, area.Width)

			row++
		}
	}
}

// filterLabels returns the filter's pills, in filter order.
//
// Returns:
//   - []string: the labels.
func filterLabels() []string {
	return []string{"Errors", "Warnings", "All"}
}

// levelMark returns an entry's mark and its color. That is a cross for an error, a triangle for a
// warning, and a dot for the rest.
//
// Parameters:
//   - level: the entry's level.
//   - pal: the styles to draw with.
//
// Returns:
//   - string: the mark.
//   - canvas.Style: its style.
func levelMark(level zerolog.Level, pal *style.Palette) (string, canvas.Style) {
	switch {
	case level >= zerolog.ErrorLevel:
		return style.GlyphFailed, pal.Style(theme.Error, theme.Background, false)
	case level == zerolog.WarnLevel:
		return style.GlyphSignIn, pal.Style(theme.Warning, theme.Background, false)
	default:
		return style.GlyphStatus, pal.Dim
	}
}

// levelName names an entry's level in the details, which is error, warning, or info.
//
// Parameters:
//   - level: the level.
//
// Returns:
//   - string: the name.
func levelName(level zerolog.Level) string {
	switch {
	case level >= zerolog.ErrorLevel:
		return "error"
	case level == zerolog.WarnLevel:
		return "warning"
	default:
		return "info"
	}
}

// oneLine turns the line breaks of a text into spaces, so it fits one row.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text on one line.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
