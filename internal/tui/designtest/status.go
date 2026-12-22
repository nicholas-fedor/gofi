// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// statusReader reads the rows of a dialog's offscreen drawing as status lines, against the status
// line of each tone drawn over a fresh drawing of the dialog.
type statusReader struct {
	// tb is the test.
	tb testing.TB
	// shown is the dialog, which draws the frames read afresh.
	shown box.Drawer
	// drawn is the dialog's offscreen drawing.
	drawn *canvas.Canvas
	// rows are the plain rows of drawn.
	rows []string
}

// StatusLine returns the text of the status line a form dialog draws, with the tone its mark shows.
//
// The status line is the lowest row inside the box that [form.DrawStatus] draws exactly as it
// shows, one text inset in. A row that shows a tone's mark and its text as [form.DrawStatus] draws
// them, but the mark in another color, fails the test. A failure mark in the warning color is such
// a row.
//
// A dialog with no status row shows a blank status line.
//
// Parameters:
//   - tb: the test.
//   - shown: the dialog.
//
// Returns:
//   - form.Status: the status line, with [form.ToneNone] and no text for a blank one.
func StatusLine(tb testing.TB, shown box.Drawer) form.Status {
	tb.Helper()

	cv := offscreen(tb, shown)

	rect, ok := box.Drawn(cv)
	require.True(tb, ok, "the dialog draws its box")

	reader := statusReader{tb: tb, shown: shown, drawn: cv, rows: strings.Split(cv.Plain(), "\n")}
	place := layout.Rect{Col: rect.Col + box.Inset, Row: 0, Width: rect.Width - box.Insets, Height: 1}

	for place.Row = rect.Row + rect.Height - style.BorderCells; place.Row > rect.Row; place.Row-- {
		status, matched, recolored := reader.at(&place)

		switch {
		case matched:
			return status
		case recolored:
			require.Failf(tb, "the status line's mark shows in no tone", "row %d", place.Row)

			return form.Status{Text: "", Tone: form.ToneNone}
		default:
		}
	}

	return form.Status{Text: "", Tone: form.ToneNone}
}

// at reads a row of the drawing as a status line, by drawing each tone's status line over a fresh
// drawing of the dialog and comparing the cells.
//
// Parameters:
//   - place: the status line's row, first column, and width.
//
// Returns:
//   - status: the status line the row shows, when it matched.
//   - matched: whether a tone's status line matches the row exactly.
//   - recolored: whether the row shows a tone's mark glyph and text in place, with the mark in another
//     color.
//
//nolint:nonamedreturns // Same-type returns need names.
func (r *statusReader) at(place *layout.Rect) (status form.Status, matched, recolored bool) {
	r.tb.Helper()

	var line strings.Builder

	for at := range place.Width {
		line.WriteString(CellText(r.tb, r.rows[place.Row], place.Col+at))
	}

	mark, text, found := strings.Cut(line.String(), " ")
	if !found || mark == "" {
		return form.Status{Text: "", Tone: form.ToneNone}, false, false
	}

	marked := canvas.Width(mark)

	for _, tone := range []form.Status{
		{Text: "", Tone: form.ToneBusy},
		{Text: "", Tone: form.ToneDone},
		{Text: "", Tone: form.ToneFailed},
		{Text: "", Tone: form.ToneWarn},
	} {
		tone.Text = strings.TrimRight(text, " ")

		over := offscreen(r.tb, r.shown)
		form.DrawStatus(over, place.Col, place.Row, place.Width, &tone, Palette(r.tb))

		overRow := strings.Split(over.Plain(), "\n")[place.Row]

		sameText := r.same(over, overRow, place.Row, place.Col+marked, place.Width-marked)
		if sameText && r.same(over, overRow, place.Row, place.Col, marked) {
			return tone, true, false
		}

		sameGlyph := CellText(r.tb, overRow, place.Col) == mark

		recolored = recolored || (sameText && sameGlyph)
	}

	return form.Status{Text: "", Tone: form.ToneNone}, false, recolored
}

// same reports whether another drawing has the same text in the same style as this one across
// cells of a row.
//
// Parameters:
//   - over: the other drawing.
//   - overRow: the row's plain text in over.
//   - row: the row.
//   - col: the first cell.
//   - width: how many cells.
//
// Returns:
//   - bool: whether the cells match.
func (r *statusReader) same(over *canvas.Canvas, overRow string, row, col, width int) bool {
	r.tb.Helper()

	for at := col; at < col+width; at++ {
		sameText := CellText(r.tb, r.rows[row], at) == CellText(r.tb, overRow, at)
		if !sameText || r.drawn.StyleAt(at, row) != over.StyleAt(at, row) {
			return false
		}
	}

	return true
}
