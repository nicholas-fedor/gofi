// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestCardCell covers a card reading the cells a row has and nothing for the cells a row
// still loading lacks.
func TestCardCell(t *testing.T) {
	t.Parallel()

	row := table.Row{
		Cells: []string{"Dummy", "Portishead", "1994"}, Note: nil, Playing: false, Pending: false, Favorite: false,
		Failed: false, Selected: false,
	}
	short := table.Row{
		Cells: []string{style.GlyphPending}, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false, Selected: false,
	}

	assert.Equal(t, "Dummy", cardCell(&row, CellTitle))
	assert.Equal(t, "Portishead", cardCell(&row, CellArtist))
	assert.Equal(t, "1994", cardCell(&row, CellYear))
	assert.Empty(t, cardCell(&short, CellArtist))
}

// TestCardTile covers the size of a card's cover: its art's width and height in cells.
func TestCardTile(t *testing.T) {
	t.Parallel()

	assert.Equal(t, artwork.TileSize{Cols: cardWidth, Rows: cardArtRows}, CardTile())
}

// albumCover returns the key of an album's source and its ref, which name its cover.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - source: the source's key.
//   - ref: the album's ref.
func albumCover(album *catalog.Album) (source, ref string) {
	return album.Source, album.Ref
}

// TestArt covers the art tiles the grid requests, each on the panel's background and at the
// card's own size:
//   - the cards in view come first, in order.
//   - the cards of the two screens after the view follow, then those of the screen before it,
//     each marked as one the frame does not show yet.
//   - a card whose row is still loading has no tile, in view or near it.
func TestArt(t *testing.T) {
	t.Parallel()

	g := newBoardGrid()
	board := boardList(t)
	area := layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}
	screen := boardGrid.cols * boardGrid.rows

	tile := func(at int) artwork.Want {
		row, ok := board.Row(at)
		require.True(t, ok, "row %d is loaded", at)

		return artwork.Want{
			Source: row.Source, Album: row.Ref, BG: theme.Background, Size: CardTile(), Sized: true, Ahead: false,
		}
	}
	near := func(at int) artwork.Want {
		want := tile(at)
		want.Ahead = true

		return want
	}

	wanted := Art(g, board, area, albumCover)
	require.Len(t, wanted, (1+aheadScreens)*screen, "the view and the screens after it, with none before the top")
	assert.Equal(t, tile(0), wanted[0])
	assert.Equal(t, tile(screen-1), wanted[screen-1])
	assert.Equal(t, near(screen), wanted[screen], "the first card after the view")

	board.Point(2 * screen)

	first, _ := g.Span(area.Width, area.Height, board.Cursor(), board.Bound())
	require.GreaterOrEqual(t, first, screen, "the view left the top by a screen or more")

	wanted = Art(g, board, area, albumCover)
	require.Len(t, wanted, (1+aheadScreens+behindScreens)*screen)
	assert.Equal(t, tile(first), wanted[0], "the cards in view come first")
	assert.Equal(t, near(first+screen), wanted[screen], "then the cards after the view")
	assert.Equal(t, near(first-screen), wanted[(1+aheadScreens)*screen], "then the cards before it")

	board.Window.Reset()
	assert.Empty(t, Art(g, board, area, albumCover), "the cards still loading have no tile")
}

// TestDrawCards covers the cards of a full layout's panel:
//   - the playing album's title after the playing marker.
//   - a pending card's title dim.
//   - the card under the cursor outlined, with its title in the accent.
//   - a note in place of a card, cut at the panel's inside.
//   - a zone with the caller's tag on each card but the note.
//   - the scrollbar in the last column, with the cards touching to leave room for it.
func TestDrawCards(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	albums := library.BoardAlbums()
	rows := listOf(pagerOf(albums, len(albums)))

	for _, msg := range run(rows.Load(t.Context(), testGen)) {
		rows.Land(&msg.PageMsg, testGen)
	}

	card := func(i int) table.Row {
		return table.Row{
			Cells: []string{albums[i].Title, albums[i].Artist, "1998"}, Note: nil, Playing: i == 0,
			Pending: i == 1, Favorite: false, Failed: false, Selected: false,
		}
	}
	note := table.Row{Cells: nil, Note: []style.Segment{
		{Style: pal.Base, Text: strings.Repeat("x", 40)}, {Style: pal.Base, Text: "never drawn"},
	}, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false}

	area := layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}
	inside := layout.Rect{Col: 1, Row: 1, Width: fullWidth - 2, Height: fullHeight - 2}
	cv := canvas.New(fullWidth, fullHeight, pal.Base)

	DrawCards(cv, &area, &inside, &Cards[catalog.Album]{
		Rows:   rows,
		Cover:  func(*catalog.Album) *artwork.Tile { return nil },
		Tag:    func(index int) any { return index },
		Shown:  []table.Row{card(0), card(1), card(2), note},
		First:  0,
		Cursor: 2,
	}, pal)

	lines := strings.Split(cv.Plain(), "\n")
	step := cardBoxWidth + gapIn(inside.Width, gridSizeOf(fullWidth, fullHeight).cols)
	titleRow := inside.Row + cardTitleRow

	assert.True(t, strings.HasPrefix(string([]rune(lines[titleRow])[inside.Col+1:]), style.GlyphPlaying+" "+albums[0].Title))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), cv.StyleAt(inside.Col+step+1, titleRow),
		"a pending card's title is dim")
	assert.Equal(t, style.CornerTopLeft, string([]rune(lines[inside.Row])[inside.Col+2*step]), "the cursor's card is outlined")
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, true), cv.StyleAt(inside.Col+2*step+1, titleRow))

	noteLine := string([]rune(lines[inside.Row])[inside.Col+3*step+1:])
	assert.True(t, strings.HasPrefix(noteLine, "xxx"))
	assert.NotContains(t, noteLine, "never", "the note stops at the panel's inside")

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	bar := scrollbar.Zone{ID: gridBar{}, First: 0, Visible: 2 * cardHeight, Total: 210 * cardHeight}
	assert.Equal(t, map[any]bool{0: true, 1: true, 2: true, bar: true}, tags, "the 1,046 albums run past the panel")
	assert.Equal(t, "▐", string([]rune(lines[inside.Row])[inside.Col+inside.Width-1]), "the bar takes the last column")
}

// TestGapIn covers the gap between cards: a column while the cards, their gaps and the
// scrollbar's column fit across the panel, and none when the cards alone fill it, as on the
// 120x36 board.
func TestGapIn(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 0, gapIn(94, 5), "five cards and four gaps leave no column for the bar")
	assert.Equal(t, 1, gapIn(95, 5))
	assert.Equal(t, 1, gapIn(60, 3))
}
