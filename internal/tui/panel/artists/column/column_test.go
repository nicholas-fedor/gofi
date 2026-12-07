// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package column

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// artistsPanelRows draws one column of the Artists panel on a canvas that ends at the column's
// right edge and returns its plain rows.
//
// Parameters:
//   - t: the test.
//   - col: the column.
//
// Returns:
//   - []string: the rows of the canvas.
func artistsPanelRows(t *testing.T, col *Column) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(col.Area.Col+col.Area.Width, col.Area.Row+col.Area.Height, pal.Base)

	DrawColumn(cv, col, pal)

	return strings.Split(cv.Plain(), "\n")
}

// noteColumn returns a column 26 cells wide, as wide as the board's Artists column, that shows one
// note below its header.
//
// Parameters:
//   - title: the header text.
//   - loading: what loads in the column, such as " loading artists".
//   - gap: the note.
//
// Returns:
//   - *Column: the column.
func noteColumn(title, loading string, gap gapKind) *Column {
	return &Column{
		Title: title, Count: "", Loading: loading, Cells: nil, Lines: []Line{GapLine(gap)},
		Area: layout.Rect{Col: 0, Row: 0, Width: 26, Height: table.HeaderRows + 1}, Bar: nil, First: 0,
		Total: 0, Cursor: 0, Mark: MarkSelected,
	}
}

// TestDrawColumnScrollbar covers a column whose listing holds more rows than show. The rule stops
// a cell short of the column's right edge, and the scrollbar runs in that last column beside the
// rows.
func TestDrawColumnScrollbar(t *testing.T) {
	t.Parallel()

	lines := make([]Line, 4)
	for i := range lines {
		lines[i] = Line{Cells: []string{"Artist"}, Gap: GapNone, Playing: false, Pending: false, Favorite: false}
	}

	rows := artistsPanelRows(t, &Column{
		Title: "Artists", Count: "30", Loading: "", Cells: []CellPlace{
			{Col: Inset, Width: 10, Kind: CellPrimary, AlignRight: false},
		},
		Lines: lines, Area: layout.Rect{Col: 0, Row: 0, Width: 12, Height: table.HeaderRows + 4},
		Bar: "artists", First: 0, Total: 30, Cursor: 1, Mark: MarkSelected,
	})

	assert.Equal(t, strings.Repeat("─", 11)+" ", rows[1])

	for _, row := range rows[table.HeaderRows:] {
		assert.Equal(t, " Artist    ▐", row)
	}
}

// TestArtistsListGaps covers the lines a paged column shows where it has no row of its own:
//   - the loading note.
//   - the failure note.
//   - a dim ellipsis for a row still loading.
//   - no line for a listing that holds nothing.
func TestArtistsListGaps(t *testing.T) {
	t.Parallel()

	assert.Equal(t, GapLoading, ListGaps.Loading.Gap)
	assert.Equal(t, GapFailed, ListGaps.Failed.Gap)
	assert.Equal(t, []string{style.GlyphPending}, ListGaps.Pending.Cells)
	assert.True(t, ListGaps.Pending.Pending)
	assert.Empty(t, ListGaps.Empty)
}
