// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestNoteRows covers the row of a list that holds nothing, with its note in text-dim. It also
// covers the row of a page that failed to load, which names the key that loads it again.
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
