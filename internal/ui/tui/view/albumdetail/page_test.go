// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// emptyPage returns a page of a list that loaded empty, with the hint and the empty row given.
func emptyPage(hint, empty string) Page {
	return Page{
		Cover: nil, List: &List{Loaded: true},
		Columns: func(part *layout.Rect) table.Table { return TrackTable(part, nil) },
		Row:     func(int) table.Row { return table.Row{} },
		Title:   "Favorites", Footer: "", Artist: "gofi", Meta: "", Encoding: "", Hint: hint, Loading: "", Empty: empty,
		Favorite: false,
	}
}

// TestDrawPageEmpty covers the one row a list that loaded empty shows when the page names it, the
// hint the page gives at the right of the title row, and nothing below the rule otherwise.
func TestDrawPageEmpty(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}

	page := emptyPage("x remove"+style.Separator+BackHint, "No favorites yet")
	cv := canvas.New(area.Width, area.Height, pal.Base)
	DrawPage(cv, &area, &page, pal)

	rows := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, rows[2], "Favorites")
	assert.True(t, strings.HasSuffix(rows[2], "x remove · esc back │"), rows[2])
	assert.Contains(t, rows[13], "No favorites yet")
	assert.Equal(t, BackZone{}, cv.Zones()[0].Tag, "the back hint is the first zone")

	page = emptyPage(BackHint, "")
	cv = canvas.New(area.Width, area.Height, pal.Base)
	DrawPage(cv, &area, &page, pal)

	assert.Equal(t, "│"+strings.Repeat(" ", 94)+"│", strings.Split(cv.Plain(), "\n")[13], "no row without a copy")
}

// TestDrawTitle covers the title of a page, which a favorite follows with the favorite's mark in
// the accent, cut to leave the mark room, and which shows alone otherwise.
func TestDrawTitle(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	page := Page{Title: "Mezzanine"}

	cv := canvas.New(12, 1, pal.Base)
	drawTitle(cv, 0, 0, 12, &page, pal)
	assert.Equal(t, "Mezzanine   ", cv.Plain())

	page.Favorite = true

	cv = canvas.New(12, 1, pal.Base)
	drawTitle(cv, 0, 0, 12, &page, pal)
	assert.Equal(t, "Mezzanine * ", cv.Plain())
	assert.Equal(t, pal.Accent, cv.StyleAt(10, 0))

	cv = canvas.New(8, 1, pal.Base)
	drawTitle(cv, 0, 0, 8, &page, pal)
	assert.Equal(t, "Mezza… *", cv.Plain())
}

// TestTile covers the size of a detail's cover, from the board.
func TestTile(t *testing.T) {
	t.Parallel()

	assert.Equal(t, artwork.TileSize{Cols: 16, Rows: 8}, Tile())
}
