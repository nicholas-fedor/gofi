// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// cell is a cell of a rendered row.
type cell struct {
	// paint is the escape sequence in effect at the cell, or "" before the row's first one.
	paint string
	// text is the character the cell shows, with any marks that combine with it.
	text string
}

// escapeStart starts an escape sequence of a rendered canvas.
const escapeStart = "\x1b["

// CellStyle returns the escape sequence in effect at a cell of a rendered row. The second cell of a
// wide character reads as its first. It fails the test for a column past the row's cells.
//
// Parameters:
//   - t: the test.
//   - row: a row of [canvas.Canvas.Render].
//   - col: the cell's column.
//
// Returns:
//   - string: the escape sequence.
func CellStyle(t *testing.T, row string, col int) string {
	t.Helper()

	return cellAt(t, row, col).paint
}

// CellText returns the character a cell of a rendered row shows.
//
// The row's escape sequences take no cells. The second cell of a wide character reads as its
// first. It fails the test for a column past the row's cells.
//
// Parameters:
//   - tb: the test.
//   - row: a row of [canvas.Canvas.Render] or [canvas.Canvas.Plain].
//   - col: the cell's column.
//
// Returns:
//   - string: the character, with any marks that combine with it.
func CellText(tb testing.TB, row string, col int) string {
	tb.Helper()

	return cellAt(tb, row, col).text
}

// SGR returns the escape sequence a rendered canvas starts a run of a style with.
//
// Parameters:
//   - paint: the style.
//
// Returns:
//   - string: the escape sequence.
func SGR(paint canvas.Style) string {
	run, _, _ := strings.Cut(canvas.New(1, 1, paint).Render(), " ")

	return run
}

// StyleAt returns the escape sequence in effect where text first starts on a rendered row, whose
// paths have slashes as [Slashes] gives them.
//
// Parameters:
//   - t: the test.
//   - row: a row of [canvas.Canvas.Render].
//   - text: the text to find.
//
// Returns:
//   - string: the last escape sequence before the text.
func StyleAt(t *testing.T, row, text string) string {
	t.Helper()

	row = Slashes(row)

	at := strings.Index(row, text)
	require.GreaterOrEqual(t, at, 0, "%q is on the row", text)

	start := strings.LastIndex(row[:at], escapeStart)
	require.GreaterOrEqual(t, start, 0, "a style precedes %q", text)

	return row[start : start+strings.IndexByte(row[start:], 'm')+1]
}

// StyleCode returns the escape sequence a canvas emits for a style.
//
// Parameters:
//   - t: the test.
//   - paint: the style.
//
// Returns:
//   - string: the escape sequence.
func StyleCode(t *testing.T, paint canvas.Style) string {
	t.Helper()

	cv := canvas.New(1, 1, paint)
	cv.Text(0, 0, "x", paint, 1)

	out := cv.Render()

	return out[:strings.IndexByte(out, 'm')+1]
}

// cellAt reads a cell of a rendered row.
//
// The second cell of a wide character reads as its first. It fails the test for a column past the
// row's cells.
//
// Parameters:
//   - tb: the test.
//   - row: a row of [canvas.Canvas.Render] or [canvas.Canvas.Plain].
//   - col: the cell's column.
//
// Returns:
//   - cell: the cell.
func cellAt(tb testing.TB, row string, col int) cell {
	tb.Helper()

	require.GreaterOrEqual(tb, col, 0, "the column is on the row")

	rest, active, at := row, "", 0

	for rest != "" {
		if strings.HasPrefix(rest, escapeStart) {
			end := strings.IndexByte(rest, 'm')
			require.GreaterOrEqual(tb, end, 0, "an escape sequence on the row ends")

			active, rest = rest[:end+1], rest[end+1:]

			continue
		}

		cluster, width := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		if col < at+width {
			return cell{paint: active, text: cluster}
		}

		at, rest = at+width, rest[len(cluster):]
	}

	require.Failf(tb, "column past the row", "column %d is past the row's %d cells", col, at)

	return cell{paint: "", text: ""}
}
