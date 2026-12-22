// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// rowTag is the tag the tests give a table's rows.
type rowTag struct {
	// index is the row's place in the listing.
	index int
}

// testTable returns a table of three columns, the last right-aligned, with a playing row, the
// cursor's row, a favorite, and a note row.
//
// Parameters:
//   - pal: the palette.
//
// Returns:
//   - Table: the table.
func testTable(pal *style.Palette) Table {
	return Table{
		Columns: []Column{
			{Title: "Album", Col: 2, Width: 8, AlignRight: false},
			{Title: "Artist", Col: 11, Width: 6, AlignRight: false},
			{Title: LengthTitle, Col: 18, Width: LengthWidth, AlignRight: true},
		},
		Rows: []Row{
			{Cells: []string{"Blue Train", "John", "42:28"}, Note: nil, Playing: true, Pending: false, Favorite: false, Failed: false},
			{Cells: []string{"Kind of Blue", "Miles", "45:44"}, Selected: false, Note: nil, Playing: false, Pending: false, Favorite: false, Failed: false},
			{Cells: []string{"Moanin'"}, Note: nil, Playing: false, Pending: false, Favorite: true, Failed: false},
			EmptyRow("No albums yet", pal),
		},
		MarkerCol: 0, Cursor: 1, Others: MutedFrom,
	}
}

// TestDraw covers a drawn table:
//   - the header with a right-aligned title ending where its values do.
//   - the rule below it leaving the last cell free.
//   - the playing and favorite markers.
//   - values cut to their columns.
//   - a note row from the first column.
//   - the cursor's row in the selection colors with its title marked.
//   - the rows that do not fit left out.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(25, 7, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 25, Height: 6}
	tbl := testTable(pal)

	Draw(cv, &area, &tbl, pal)

	assert.Equal(t, strings.Join([]string{
		"  Album    Artist Length ",
		"──────────────────────── ",
		"▶ Blue Tr… John    42:28 ",
		"  Kind of… Miles   45:44 ",
		"* Moanin'                ",
		"  No albums yet          ",
		"                         ",
	}, "\n"), cv.Plain())

	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, true), cv.StyleAt(2, 0), "the header")
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), cv.StyleAt(2, 2), "the playing row")
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(2, 3), "the cursor's row")
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, false), cv.StyleAt(22, 3))
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, false), cv.StyleAt(0, 4), "the favorite's mark")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), cv.StyleAt(2, 5), "the note")

	zone, ok := cv.Zones().At(2, 3)
	require.True(t, ok)
	assert.Equal(t, CursorZone{}, zone.Tag)
}

// TestMarkRows covers each visible row that holds a value taking the tag of its place in the
// listing, and a note row taking none.
func TestMarkRows(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(25, 6, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 25, Height: 6}
	tbl := testTable(pal)

	MarkRows(cv, &area, &tbl, 10, func(index int) any { return rowTag{index: index} })

	for row, want := range []int{10, 11, 12} {
		zone, ok := cv.Zones().At(5, HeaderRows+row)
		require.True(t, ok, "row %d", row)
		assert.Equal(t, rowTag{index: want}, zone.Tag)
	}

	_, ok := cv.Zones().At(5, HeaderRows+3)
	assert.False(t, ok, "the note row takes no click")
}

// gofiPalette returns the palette of the default built-in theme.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *style.Palette: the palette.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

// TestArrowed covers the arrow on the title of the column a list is ordered by. It comes after a
// title aligned left and before one aligned right, and points down while the highest value comes
// first. A column outside the table has none.
//
// The columns given stay as they were.
func TestArrowed(t *testing.T) {
	t.Parallel()

	columns := []Column{{Title: "Title", Col: 0, Width: 10, AlignRight: false}, {Title: "Length", Col: 12, Width: 6, AlignRight: true}}

	assert.Equal(t, "Title↑", Arrowed(columns, 0, false)[0].Title)
	assert.Equal(t, "Title↓", Arrowed(columns, 0, true)[0].Title)
	assert.Equal(t, "↑Length", Arrowed(columns, 1, false)[1].Title)
	assert.Equal(t, columns, Arrowed(columns, -1, false), "no column")
	assert.Equal(t, columns, Arrowed(columns, 5, false), "a place past the columns")
	assert.Equal(t, "Title", columns[0].Title, "the columns given stay")
}

// TestGutter covers the cells beside a table's rows. Those are the area's last column from below
// the header and its rule to the bottom.
func TestGutter(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27}
	assert.Equal(t, layout.Rect{Col: 118, Row: 4, Width: 1, Height: 25}, Gutter(&area))
}
