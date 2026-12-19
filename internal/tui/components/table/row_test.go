// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestNoteRows covers the row of an empty list, with its note in text-dim. It also covers the row
// of a page that failed to load, which shows the key that loads it again.
func TestNoteRows(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	empty := EmptyRow("No stations yet", pal)
	assert.Equal(t, []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: "No stations yet"}},
		empty.Note)
	assert.Nil(t, empty.Cells)

	cv := canvas.New(30, 1, pal.Base)
	DrawNote(cv, 1, 0, FailedRow(pal).Note)
	assert.Equal(t, " × load failed · ctrl+r       ", cv.Plain())
	assert.Equal(t, pal.Style(theme.Error, theme.Background, false), cv.StyleAt(1, 0))
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), cv.StyleAt(17, 0))
}

// TestDrawRow covers a row's cells in their columns, with a right-aligned value ending where its
// column does. A row with fewer cells than columns leaves the rest blank.
func TestDrawRow(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	tbl := Table{
		Columns: []Column{
			{Title: "", Col: 2, Width: 5, AlignRight: false},
			{Title: "", Col: 8, Width: 4, AlignRight: true},
			{Title: "", Col: 13, Width: 3, AlignRight: false},
		},
		Rows: nil, MarkerCol: 0, Cursor: -1, Others: 1,
	}
	data := Row{
		Cells: []string{"Abbey Road", "47"}, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false, Selected: false,
	}
	styles := PlainStyles(&data, pal)
	cv := canvas.New(16, 1, pal.Base)

	DrawRow(cv, 0, &tbl, &data, &styles)

	assert.Equal(t, "  Abbe…   47    ", cv.Plain())
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), cv.StyleAt(2, 0), "a pending row is dim")
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), cv.StyleAt(10, 0), "from others on")
}

// TestDrawRowTag covers a tag two cells after the first value, in text-dim away from the cursor
// and in the cursor's style on it. A value too long for both is cut short and the tag shows in
// full. A column too narrow for the tag shows the value alone.
func TestDrawRowTag(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	data := Row{Cells: []string{"Road Trip 2026"}, Tag: "read-only"}

	for _, tc := range []struct {
		name  string
		width int
		want  string
	}{
		{name: "room for both", width: 30, want: "Road Trip 2026  read-only     "},
		{name: "value cut short", width: 15, want: "Roa…  read-only"},
		{name: "no room for the tag", width: 10, want: "Road Trip…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tbl := Table{Columns: []Column{{Title: "", Col: 0, Width: tc.width, AlignRight: false}}, Cursor: -1}
			styles := PlainStyles(&data, pal)
			cv := canvas.New(tc.width, 1, pal.Base)

			DrawRow(cv, 0, &tbl, &data, &styles)
			assert.Equal(t, tc.want, cv.Plain())
		})
	}

	tbl := Table{Columns: []Column{{Title: "", Col: 0, Width: 30, AlignRight: false}}, Cursor: -1}
	plain, cursor := PlainStyles(&data, pal), CursorStyles(pal)
	cv := canvas.New(30, 2, pal.Base)

	DrawRow(cv, 0, &tbl, &data, &plain)
	DrawRow(cv, 1, &tbl, &data, &cursor)
	assert.Equal(t, pal.Style(theme.Text, theme.Background, false), cv.StyleAt(0, 0))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), cv.StyleAt(16, 0), "the tag is dim")
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, false), cv.StyleAt(16, 1),
		"on the cursor the tag takes the selection's text, at weight 400")
}

// TestDrawMarker covers the marker cell:
//   - the playing marker before the failed mark.
//   - the failed mark before the selection mark.
//   - the selection mark before the favorite's.
//   - the favorite's mark alone.
//   - no mark at all.
func TestDrawMarker(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	styles := PlainStyles(&Row{
		Cells: nil, Note: nil, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false,
	}, pal)

	tests := []struct {
		// name names the case.
		name string
		// row holds the marks.
		row Row
		// want is the marker cell.
		want string
	}{
		{"playing", Row{
			Cells: nil, Note: nil, Playing: true, Pending: false, Favorite: true, Failed: true, Selected: true,
		}, style.GlyphPlaying},
		{"failed", Row{
			Cells: nil, Note: nil, Playing: false, Pending: false, Favorite: true, Failed: true, Selected: true,
		}, style.GlyphFailed},
		{"selected", Row{
			Cells: nil, Note: nil, Playing: false, Pending: false, Favorite: true, Failed: false, Selected: true,
		}, style.GlyphSelected},
		{"favorite", Row{
			Cells: nil, Note: nil, Playing: false, Pending: false, Favorite: true, Failed: false, Selected: false,
		}, style.GlyphFavorite},
		{"none", Row{
			Cells: nil, Note: nil, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false,
		}, " "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(1, 1, pal.Base)
			DrawMarker(cv, 0, 0, &tt.row, &styles)
			assert.Equal(t, tt.want, cv.Plain())
		})
	}
}

// shifter scrolls every text by showing its last cells, so a test sees which cells scrolled.
type shifter struct{}

// Scroll returns the last width cells of a text.
//
// Parameters:
//   - text: the text.
//   - width: the width in cells.
//
// Returns:
//   - string: the cells.
func (shifter) Scroll(text string, width int) string {
	return text[max(len(text)-width, 0):]
}

// Phase keeps every loop still.
//
// Returns:
//   - float64: always 0.
//   - bool: always false.
func (shifter) Phase(time.Duration) (float64, bool) {
	return 0, false
}

// TestCursorRowScrolls covers the title of the cursor row scrolling where it is cut, through the
// canvas's scroller, while its panel has the focus. The other columns, the rows away from the
// cursor and the cursor row of a panel without focus stay cut short.
func TestCursorRowScrolls(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	tbl := Table{Columns: []Column{
		{Title: "", Col: 0, Width: 8, AlignRight: false},
		{Title: "", Col: 9, Width: 8, AlignRight: false},
	}, Cursor: 0}
	data := Row{Cells: []string{"Everything in Its", "Radiohead Kid A"}}

	draw := func(styles Styles) string {
		cv := canvas.New(17, 1, canvas.Style{})
		cv.MoveWith(shifter{})
		DrawRow(cv, 0, &tbl, &data, &styles)

		return cv.Plain()
	}

	assert.Equal(t, "g in Its Radiohe…", draw(CursorStyles(pal)), "the focused cursor row's title scrolls")
	assert.Equal(t, "Everyth… Radiohe…", draw(PlainStyles(&data, pal)), "a row away from the cursor does not")

	blurred := *pal
	blurred.Blurred = true
	assert.Equal(t, "Everyth… Radiohe…", draw(CursorStyles(&blurred)), "nor does a cursor row without focus")
}

// TestBars covers a row that loads: bars on surface-alt where its values will show, the first two
// shorter than their columns and the later ones filling theirs, and, while motion is on, a band of
// the border color across them. With nothing moving, the bars do not move.
func TestBars(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	alt, lit := pal.Theme.Color(theme.SurfaceAlt), pal.Theme.Color(theme.Border)
	tbl := Table{Columns: []Column{
		{Title: "", Col: 0, Width: 10, AlignRight: false},
		{Title: "", Col: 12, Width: 10, AlignRight: false},
		{Title: "", Col: 24, Width: 4, AlignRight: true},
	}, Cursor: -1}

	cv := canvas.New(28, 1, pal.Base)
	DrawBars(cv, 0, tbl.Columns, pal)

	assert.Equal(t, alt, cv.StyleAt(0, 0).BG)
	assert.NotEqual(t, alt, cv.StyleAt(9, 0).BG, "the first bar is shorter than its column")
	assert.Equal(t, alt, cv.StyleAt(27, 0).BG, "the last column fills")
	assert.Equal(t, "                            ", cv.Plain(), "bars are blank cells")

	moving := canvas.New(28, 1, pal.Base)
	moving.MoveWith(middle{})
	DrawBars(moving, 0, tbl.Columns, pal)

	litCells := 0
	for col := range 28 {
		if moving.StyleAt(col, 0).BG == lit {
			litCells++
		}
	}

	assert.Positive(t, litCells, "the band lights the bars it crosses")
	assert.LessOrEqual(t, litCells, shimmerBand)
}

// middle stands every loop at its middle.
type middle struct{}

// Scroll cuts every text short.
//
// Parameters:
//   - text: the text.
//   - width: the width in cells.
//
// Returns:
//   - string: the cut text.
func (middle) Scroll(text string, width int) string {
	return canvas.Fit(text, width)
}

// Phase stands every loop at its middle.
//
// Returns:
//   - float64: half the loop.
//   - bool: always true.
func (middle) Phase(time.Duration) (float64, bool) {
	return 0.5, true
}
