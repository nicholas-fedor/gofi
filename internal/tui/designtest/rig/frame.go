// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Toast is a toast as the frame shows it.
type Toast struct {
	// Title is the text after the mark in the top border.
	Title string
	// Body is the text inside the box, without the blank cells after it.
	Body string
}

// toastRows is how many rows a toast takes, which are its top border, its body, and its bottom
// border.
const toastRows = 3

// Cell returns where text first shows on the frame and fails the test when it does not show.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - col: the column of the text's first cell.
//   - row: its row.
//
//nolint:nonamedreturns // Same-type returns need names.
func (r *Rig) Cell(text string) (col, row int) {
	r.tb.Helper()

	rows := r.Lines()

	col, row, found := designtest.Locate(rows, text)
	require.True(r.tb, found, "%q is not on the frame\n%s", text, strings.Join(rows, "\n"))

	return col, row
}

// CursorTexts returns the texts the main panel draws in the bold selection, which marks the primary
// cell of the cursor row in the list or column in focus.
//
// The main panel is what shows below and right of the corner of the border that opens with the
// panel's title. It fails the test when the title does not show.
//
// Parameters:
//   - panel: the start of the main panel's title, such as Tracks.
//
// Returns:
//   - []string: the texts, trimmed, top down, and left to right, or nil when none shows.
func (r *Rig) CursorTexts(panel string) []string {
	r.tb.Helper()

	from, top := r.Cell("╭─ " + panel)
	selected := designtest.SGR(designtest.Palette(r.tb).Style(theme.SelectionFg, theme.SelectionBg, true))

	var texts []string

	for _, rest := range r.Rows()[top+1:] {
		active, col, run := "", 0, ""

		for rest != "" {
			if strings.HasPrefix(rest, "\x1b[") {
				end := strings.IndexByte(rest, 'm')
				require.GreaterOrEqual(r.tb, end, 0, "an escape sequence on the row ends")

				active, rest = rest[:end+1], rest[end+1:]

				continue
			}

			cluster, width := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)

			if active == selected && col >= from {
				run += cluster
			} else if text := strings.TrimSpace(run); text != "" {
				texts, run = append(texts, text), ""
			} else {
				run = ""
			}

			col, rest = col+width, rest[len(cluster):]
		}

		if text := strings.TrimSpace(run); text != "" {
			texts = append(texts, text)
		}
	}

	return texts
}

// Frame returns the frame the TUI shows as plain text, one row per line.
//
// Returns:
//   - string: the rows, joined by newlines.
func (r *Rig) Frame() string {
	return strings.Join(r.Lines(), "\n")
}

// CaretFrame returns the frame as [Rig.Frame] does, with [designtest.CaretMark] on the cell where
// the terminal's cursor shows, which marks where typing goes.
//
// Returns:
//   - string: the rows, joined by newlines.
func (r *Rig) CaretFrame() string {
	lines := r.Lines()

	cursor := r.Screen().View().Cursor
	if cursor == nil || len(lines) == 0 {
		return strings.Join(lines, "\n")
	}

	cv := canvas.New(ansi.StringWidth(lines[0]), len(lines), canvas.Style{})
	for row, line := range lines {
		cv.Text(0, row, line, canvas.Style{}, -1)
	}

	cv.Text(cursor.X, cursor.Y, designtest.CaretMark, canvas.Style{}, 1)

	return cv.Plain()
}

// Lines returns the rows of the frame the TUI shows, as plain text, each as wide as the window. The
// paths on them have slashes, as [designtest.Slashes] gives them.
//
// Returns:
//   - []string: the rows.
func (r *Rig) Lines() []string {
	rows := r.Rows()
	for i, row := range rows {
		rows[i] = designtest.Slashes(ansi.Strip(row))
	}

	return rows
}

// Rows returns the rows of the frame the TUI shows as the terminal gets them, with the escape
// sequences that style each run of cells. [designtest.StyleAt] reads the style of a text on a row,
// and [designtest.CellStyle] reads the style of a cell.
//
// Returns:
//   - []string: the rows.
func (r *Rig) Rows() []string {
	return strings.Split(r.Screen().View().Content, "\n")
}

// Toasts returns the toasts the frame shows from the top down.
//
// A toast is a box three rows tall, with a mark one cell wide and the title in its top border and
// the body in the one row inside it.
//
// Returns:
//   - []Toast: the toasts, or nil when none shows.
func (r *Rig) Toasts() []Toast {
	lines := r.Lines()

	var shown []Toast

	for row := 0; row+toastRows <= len(lines); row++ {
		rest, col := lines[row], 0

		for {
			before, after, ok := strings.Cut(rest, "╭")
			if !ok {
				break
			}

			col += canvas.Width(before)

			if toast, ok := toastAt(lines[row:row+toastRows], col); ok {
				shown = append(shown, toast)
			}

			rest, col = after, col+1
		}
	}

	return shown
}

// toastAt reads the toast whose top left corner sits at a column of the first of three rows.
//
// Parameters:
//   - rows: the toast's rows, as plain text.
//   - col: the column of the top left corner.
//
// Returns:
//   - Toast: the toast.
//   - bool: whether the rows show a toast there.
func toastAt(rows []string, col int) (Toast, bool) {
	none := Toast{Title: "", Body: ""}

	border, _, closed := strings.Cut(ansi.Cut(rows[0], col, canvas.Width(rows[0])), "╮")
	width := canvas.Width(border) + 1

	inner, open := strings.CutPrefix(border, "╭─ ")
	mark, titled, marked := strings.Cut(inner, " ")
	title, trail, ruled := strings.Cut(titled, " ─")

	if !closed || !open || !marked || !ruled || canvas.Width(mark) != 1 || strings.Trim(trail, "─") != "" {
		return none, false
	}

	body, opened := strings.CutPrefix(ansi.Cut(rows[1], col, col+width), "│ ")
	body, shut := strings.CutSuffix(body, " │")
	bottom := ansi.Cut(rows[2], col, col+width)

	// The bottom rule runs under the top border, except for the left corner.
	rule := strings.Repeat("─", canvas.Width(border)-1)

	if !opened || !shut || bottom != "╰"+rule+"╯" {
		return none, false
	}

	return Toast{Title: title, Body: strings.TrimRight(body, " ")}, true
}
