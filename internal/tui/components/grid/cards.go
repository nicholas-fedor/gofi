// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Cards is a grid's cards as they draw. It holds the rows of the cards in view and the listing
// they come from. It also holds the cursor and the cover and the zone of each card.
type Cards[T any] struct {
	// Rows is the listing the cards show.
	Rows *list.List[T]
	// Cover returns the cover of a card's row, or nil while the placeholder shows.
	Cover func(row *T) *artwork.Tile
	// Tag returns the tag of a card's zone, by the card's place in the listing.
	Tag func(index int) any
	// Shown are the table rows of the cards in view, as [Rows] gives them. Their cells are the
	// title, the artist and the year, or the line a playlist shows in the year's place.
	Shown []table.Row
	// First is the place in the listing of the first card in view.
	First int
	// Cursor is the place in the listing of the card under the cursor.
	Cursor int
}

// Lines of a card, from the 120x36 grid board.
const (
	// cardTitleRow is the row of a card's title, below the outline and the art. The artist and
	// the year follow it.
	cardTitleRow = 1 + cardArtRows
	// playingMarkCells is the playing marker and the space after it, before the title.
	playingMarkCells = 2
)

// The cards near the view whose covers are drawn ahead of a scroll.
const (
	// aheadScreens is how many screens of cards after the view have their covers drawn.
	aheadScreens = 2
	// behindScreens is how many screens of cards before the view have their covers drawn.
	behindScreens = 1
)

// DrawCards draws a grid's cards inside a panel:
//   - a loaded row shows its cover once loaded, or the art placeholder until then. Its title,
//     artist and year show below.
//   - a row still loading shows the placeholder and a dim ellipsis.
//   - the loading and failure notes take the place of the first card that did not load.
//
// The cursor draws an outline around its card. Each card is marked with the tag cards gives it.
// The cards keep a column apart while the panel leaves room for that beside the scrollbar, and
// touch otherwise. The scrollbar runs in the panel's last column while more card rows follow than
// show.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel, including its border, which sets how many cards fit across.
//   - inside: the inside of the panel.
//   - cards: what the cards show.
//   - pal: the styles to draw with.
func DrawCards[T any](cv *canvas.Canvas, area, inside *layout.Rect, cards *Cards[T], pal *style.Palette) {
	size := gridSizeOf(area.Width, area.Height)
	cols, gap := size.cols, gapIn(inside.Width, size.cols)

	for i := range cards.Shown {
		box := layout.Rect{
			Col:    inside.Col + i%cols*(cardBoxWidth+gap),
			Row:    inside.Row + i/cols*cardHeight,
			Width:  cardBoxWidth,
			Height: cardHeight,
		}

		row := &cards.Shown[i]

		if len(row.Note) > 0 {
			drawCardNote(cv, &box, inside.Col+inside.Width-1, row.Note)

			continue
		}

		styles := cardStyles(row, pal)
		if cards.First+i == cards.Cursor {
			focusCard(cv, &box, &styles, pal)
		}

		shown, _ := cards.Rows.Row(cards.First + i)

		drawCard(cv, &box, row, &styles, cards.Cover(&shown), pal)
		cv.MarkHover(box.Col, box.Row, box.Width, box.Height, cards.Tag(cards.First+i))
	}

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: gridBar{}, Track: scrollbar.Column(inside), First: cards.First / cols * cardHeight,
		Visible: size.rows * cardHeight, Total: paging.CardRows(cards.Rows.Bound(), cols) * cardHeight,
		Focused: !pal.Blurred,
	}, pal)
}

// gapIn returns the blank columns between two cards across the inside of a panel: one while the
// cards, their gaps and the scrollbar's column fit, and none otherwise.
//
// Parameters:
//   - width: the width of the inside of the panel.
//   - cols: how many cards fit across.
//
// Returns:
//   - int: the gap.
func gapIn(width, cols int) int {
	if cols*cardBoxWidth+(cols-1)*cardGap+1 <= width {
		return cardGap
	}

	return 0
}

// CardTile returns the size of a card's cover in the grid, from the grid board.
//
// Returns:
//   - artwork.TileSize: the size.
func CardTile() artwork.TileSize {
	return artwork.TileSize{Cols: cardWidth, Rows: cardArtRows}
}

// Art returns the art tiles of the cards a panel shows, whose covers load for the main panel's
// background. The tiles of the cards two screens after the view and one screen before it follow,
// so their covers are drawn before a scroll shows them.
//
// A card whose row is still loading has no tile.
//
// Parameters:
//   - g: the grid.
//   - rows: the rows the grid shows.
//   - area: the panel, including its border.
//   - cover: the key of a row's source and the ref of its cover there, such as an album's.
//
// Returns:
//   - []artwork.Want: one tile per loaded card in view, then one per loaded card near the view.
func Art[T any](
	g *State, rows *list.List[T], area layout.Rect, cover func(row *T) (source, ref string),
) []artwork.Want {
	first, cards := g.Span(area.Width, area.Height, rows.Cursor(), rows.Bound())
	wanted := make([]artwork.Want, 0, (1+aheadScreens+behindScreens)*cards)

	// The cards in view come first, which the covers ask of the tiles a frame shows.
	spans := [][2]int{
		{first, first + cards},
		{first + cards, first + (1+aheadScreens)*cards},
		{first - behindScreens*cards, first},
	}

	for _, span := range spans {
		for i := max(span[0], 0); i < span[1]; i++ {
			row, ok := rows.Row(i)
			if !ok {
				continue
			}

			source, ref := cover(&row)

			wanted = append(wanted, artwork.Want{
				Source: source, Album: ref, BG: theme.Background, Size: CardTile(), Sized: true,
				Ahead: span[0] != first,
			})
		}
	}

	return wanted
}

// drawCard draws one album card: the album's cover over the art placeholder, then the
// title, the artist and the year below it. The playing album's title follows the playing marker.
// A card whose album is still loading shows bars in place of its lines.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the card, including the cells of its outline.
//   - data: the album's table row, whose cells are the title, the artist and the year.
//   - styles: the styles of the card's lines, with the title in the accent while the card is
//     under the cursor.
//   - cover: the album's cover, or nil while the placeholder shows.
//   - pal: the styles to draw with.
func drawCard(
	cv *canvas.Canvas, box *layout.Rect, data *table.Row, styles *table.Styles, cover *artwork.Tile, pal *style.Palette,
) {
	col, row := box.Col+1, box.Row+cardTitleRow
	titleCol, titleWidth := col, cardWidth

	art := layout.Rect{Col: col, Row: box.Row + 1, Width: cardWidth, Height: cardArtRows}
	artwork.DrawCover(cv, &art, cover, pal)

	if data.Pending && len(data.Cells) == 0 {
		line := []table.Column{{Title: "", Col: col, Width: cardWidth, AlignRight: false}}
		for i := range cardTextRows {
			table.DrawBars(cv, row+i, line, pal)
		}

		return
	}

	if data.Playing {
		cv.Text(col, row, style.GlyphPlaying+" ", styles.Marker, playingMarkCells)

		titleCol, titleWidth = col+playingMarkCells, cardWidth-playingMarkCells
	}

	cv.FitText(titleCol, row, cardCell(data, CellTitle), styles.Primary, titleWidth)
	cv.FitText(col, row+1, cardCell(data, CellArtist), styles.Secondary, cardWidth)
	cv.FitText(col, row+cardTextRows-1, cardCell(data, CellYear), styles.Other, cardWidth)
}

// focusCard draws the outline around the card under the cursor and gives its title the accent.
// The accent takes the place of the playing color, while the playing marker keeps it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the card, including the cells of its outline.
//   - styles: the styles of the card's lines, whose title style it changes.
//   - pal: the styles to draw with.
func focusCard(cv *canvas.Canvas, box *layout.Rect, styles *table.Styles, pal *style.Palette) {
	style.DrawRoundBox(cv, box, pal.Style(theme.BorderFocus, theme.Background, false), pal.Style(
		theme.Text, theme.Background, false,
	))

	styles.Primary = pal.Style(theme.Accent, theme.Background, true)
}

// drawCardNote draws a loading or failure note in place of a card. It starts from the card's
// first text cell on its top row, which puts the note for the first card on the panel's first
// row, as the list's is. The cards after it are blank, which lets the note run past its card, up
// to the panel's last column, where the scrollbar runs.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the card the note takes the place of.
//   - end: the panel's last column, which the note stops before.
//   - note: the segments of the note.
func drawCardNote(cv *canvas.Canvas, box *layout.Rect, end int, note []style.Segment) {
	col := box.Col + 1

	for _, seg := range note {
		if col >= end {
			return
		}

		col += cv.Text(col, box.Row, seg.Text, seg.Style, end-col)
	}
}

// cardStyles returns the styles of a card's lines away from the cursor: the title in the
// primary style, the artist in the secondary one and the year in the other one.
//
// Parameters:
//   - data: the album's table row, whose playing flag brightens the title and whose pending
//     flag dims it.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Styles: the card's styles.
func cardStyles(data *table.Row, pal *style.Palette) table.Styles {
	title := pal.Style(theme.Text, theme.Background, false)

	switch {
	case data.Playing:
		title = pal.Style(theme.Playing, theme.Background, true)
	case data.Pending:
		title = pal.Style(theme.TextDim, theme.Background, false)
	default:
		// Other cards keep the body text.
	}

	return table.Styles{
		Primary:   title,
		Secondary: pal.Style(theme.TextMuted, theme.Background, false),
		Other:     pal.Style(theme.TextDim, theme.Background, false),
		Tag:       pal.Style(theme.TextDim, theme.Background, false),
		Marker:    pal.Style(theme.Playing, theme.Background, false),
		Favorite:  pal.Style(theme.Accent, theme.Background, false),
		Failed:    pal.Style(theme.Error, theme.Background, false),
		Selected:  pal.Style(theme.Accent, theme.Background, false),
		Scrolls:   false,
	}
}

// cardCell returns one of a card's table cells.
//
// Parameters:
//   - data: the album's table row.
//   - i: the place of the cell.
//
// Returns:
//   - string: the cell, or "" when the row has no such cell, as a row still loading does.
func cardCell(data *table.Row, i int) string {
	if i >= len(data.Cells) {
		return ""
	}

	return data.Cells[i]
}
