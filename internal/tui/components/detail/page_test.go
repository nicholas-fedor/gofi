// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// emptyPage returns a page of a list that loaded empty, with the hint and the empty row given.
//
// Parameters:
//   - hint: the hint.
//   - empty: the text of the empty row.
//
// Returns:
//   - Page: the page.
func emptyPage(hint, empty string) Page {
	return Page{
		Cover: nil, List: &List{Loaded: true},
		Columns: func(part *layout.Rect) table.Table { return TrackTable(part, nil) },
		Row:     func(int) table.Row { return table.Row{} },
		Title:   "Favorites", Footer: "", Artist: "gofi", Meta: "", Encoding: "", Hint: hint, Loading: "", Empty: empty,
		Favorite: false,
	}
}

// TestDrawPageEmpty covers a list that loaded empty:
//   - the one row it shows when the page names it.
//   - the hint the page gives at the right of the title row.
//   - nothing below the rule otherwise.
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

// TestDrawPageArtistLink covers the artist line holding the page's link as far as the artist's
// name, and holding none when the page has no link.
func TestDrawPageArtistLink(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}
	linked := emptyPage(BackHint, "")
	linked.ArtistLink = "artist"

	cv := canvas.New(area.Width, area.Height, pal.Base)
	DrawPage(cv, &area, &linked, pal)

	var marked []canvas.Zone

	for _, zone := range cv.Zones() {
		if zone.Tag == "artist" {
			marked = append(marked, zone)
		}
	}

	require.Len(t, marked, 1)
	assert.Equal(t, artistRow+1, marked[0].Cells.Row)
	assert.Equal(t, canvas.Width("gofi"), marked[0].Cells.Width)

	plain := emptyPage(BackHint, "")
	cv = canvas.New(area.Width, area.Height, pal.Base)
	DrawPage(cv, &area, &plain, pal)

	for _, zone := range cv.Zones() {
		assert.NotEqual(t, artistRow+1, zone.Cells.Row, "no zone on the artist line")
	}
}

// TestDrawTitle covers the title of a page, alone, or on a favorite's page with the favorite's mark
// after it in the accent and cut to leave the mark room.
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

// TestDrawMeta covers the meta row in text-muted and then its mark in text-dim after the row's
// separator. A row with no meta shows the mark alone, and one with no mark shows the meta alone.
func TestDrawMeta(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	for _, tc := range []struct {
		name, meta, mark, want string
	}{
		{name: "both", meta: "88 tracks", mark: "read-only", want: "88 tracks  ·  read-only "},
		{name: "mark alone", meta: "", mark: "smart", want: "smart                   "},
		{name: "meta alone", meta: "88 tracks", mark: "", want: "88 tracks               "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(24, 1, pal.Base)
			drawMeta(cv, 0, 0, 24, &Page{Meta: tc.meta, Mark: tc.mark}, pal)
			assert.Equal(t, tc.want, cv.Plain())
		})
	}

	cv := canvas.New(24, 1, pal.Base)
	drawMeta(cv, 0, 0, 24, &Page{Meta: "88 tracks", Mark: "read-only"}, pal)
	assert.Equal(t, pal.Muted, cv.StyleAt(11, 0), "the separator is the meta's")
	assert.Equal(t, pal.Dim, cv.StyleAt(14, 0), "the mark is dim")
}

// TestTile covers the size of a detail's cover, from the board.
func TestTile(t *testing.T) {
	t.Parallel()

	assert.Equal(t, artwork.TileSize{Cols: 16, Rows: 8}, Tile())
}

// TestArt covers the art tile of a detail's cover, on the panel's background.
func TestArt(t *testing.T) {
	t.Parallel()

	assert.Equal(t, artwork.Want{Source: "local", Album: "mezzanine", BG: theme.Background, Size: Tile()}, Art("local", "mezzanine"))
}

// tracksPage returns a page of tracks, with the first playing and the cursor on the second.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - Page: the page.
func tracksPage(tracks []catalog.Track) Page {
	numbers := make([]string, len(tracks))
	for i := range numbers {
		numbers[i] = strconv.Itoa(i + 1)
	}

	return Page{
		Cover: nil, List: &List{Tracks: tracks, Pos: paging.Position{Cursor: 1, Offset: 0, Free: false}, Loaded: true},
		Columns: func(part *layout.Rect) table.Table { return TrackTable(part, numbers) },
		Row:     func(at int) table.Row { return TrackRow(numbers[at], &tracks[at], at == 0) },
		Title:   "Mezzanine", Footer: "", Artist: "Massive Attack", Meta: "", Encoding: "", Hint: BackHint,
		Loading: table.LoadingTracks, Empty: "", Favorite: false,
	}
}

// TestDrawPageTracks covers the track table:
//   - the header.
//   - each track under it with a zone of its own.
//   - the playing marker on the track that plays.
//   - the cursor's row in the cursor colors.
func TestDrawPageTracks(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}
	tracks := library.DetailTracks()
	page := tracksPage(tracks)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	DrawPage(cv, &area, &page, pal)

	rows := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, rows[11], "Title")
	assert.Contains(t, rows[13], style.GlyphPlaying)
	assert.Contains(t, rows[13], tracks[0].Title)
	assert.Contains(t, rows[14], tracks[1].Title)
	assert.Equal(t, pal.Cursor, cv.StyleAt(1, 14), "the cursor's row takes the cursor colors")

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	assert.True(t, tags[RowZone{Index: 0}])
	assert.True(t, tags[RowZone{Index: 1}])
}

// TestDrawPageNotes covers the one row in place of the tracks while they load and after they
// failed to. It also covers a panel too short for the table or too narrow for the detail. Such
// panels draw no table and nothing inside the border.
func TestDrawPageNotes(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}

	loading := tracksPage(nil)
	loading.List.Loaded = false

	cv := canvas.New(area.Width, area.Height, pal.Base)
	DrawPage(cv, &area, &loading, pal)
	assert.Contains(t, strings.Split(cv.Plain(), "\n")[13], table.LoadingTracks)

	failed := tracksPage(nil)
	failed.List.Err = errDetailGone

	cv = canvas.New(area.Width, area.Height, pal.Base)
	DrawPage(cv, &area, &failed, pal)
	assert.Contains(t, strings.Split(cv.Plain(), "\n")[13], table.FailedCopy)

	short := layout.Rect{Col: 0, Row: 0, Width: 96, Height: headRows + style.BorderCells + table.HeaderRows}
	page := tracksPage(library.DetailTracks())

	cv = canvas.New(short.Width, short.Height, pal.Base)
	DrawPage(cv, &short, &page, pal)
	assert.NotContains(t, cv.Plain(), "Title", "a panel too short for the table draws none")
	assert.Contains(t, cv.Plain(), "Mezzanine")

	narrow := layout.Rect{Col: 0, Row: 0, Width: minWidth + style.BorderCells - 1, Height: 29}

	cv = canvas.New(narrow.Width, narrow.Height, pal.Base)
	DrawPage(cv, &narrow, &page, pal)
	assert.Equal(t, "│"+strings.Repeat(" ", minWidth-1)+"│", strings.Split(cv.Plain(), "\n")[2],
		"a panel too narrow draws nothing inside")
}
