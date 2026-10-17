// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestNoteRows covers the row of a list that holds nothing, its note in text-dim, and the row
// of a page that failed to load, which names the key that loads it again.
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

// TestDrawRow covers a row's cells in their columns, a right-aligned value ending where its
// column does, and a row with fewer cells than columns leaving the rest blank.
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
	data := Row{Cells: []string{"Abbey Road", "47"}, Note: nil, Playing: false, Pending: true, Favorite: false}
	styles := PlainStyles(&data, pal)
	cv := canvas.New(16, 1, pal.Base)

	DrawRow(cv, 0, &tbl, &data, &styles)

	assert.Equal(t, "  Abbe…   47    ", cv.Plain())
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), cv.StyleAt(2, 0), "a pending row is dim")
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), cv.StyleAt(10, 0), "from others on")
}
