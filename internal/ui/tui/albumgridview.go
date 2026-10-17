// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Lines of an album card, from the 120x36 grid board.
const (
	// albumCardTitleRow is the row of a card's title, below the outline and the art. The artist and
	// the year follow it.
	albumCardTitleRow = 1 + albumCardArtRows
	// cellTitle is the album title's place in an album's table cells.
	cellTitle = 0
	// cellArtist is the artist's place in an album's table cells.
	cellArtist = 1
	// cellYear is the year's place in an album's table cells.
	cellYear = 2
	// playingMarkCells is the playing marker and the space after it, before the title.
	playingMarkCells = 2
)

// drawAlbumGrid draws the Albums or the Playlists panel with its rows as a grid of cards, and the
// source or sort menu above them while it is open. It changes nothing: the grid's key handling keeps its scroll
// position, and drawing only makes sure the cursor's row shows.
//
// The cards hold the same albums as the list's rows: a loaded album shows its cover once loaded,
// or the art placeholder until then, and its title, artist and year, an album still loading
// shows the placeholder and a dim ellipsis, and the loading and failure notes take the place of
// the first card that did not load. The cursor draws an outline around its card. A click on a
// card selects it, and a double-click opens it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state, which holds the menus and the covers.
//   - sh: the shelf, which holds the rows, the name of their source, the cursor and the grid.
//   - pal: the styles to draw with.
func drawAlbumGrid(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, sh *shelf, pal *style.Palette) {
	size := gridSizeOf(area.Width, area.Height)
	cursor := sh.albumList.Cursor
	gridRows := paging.CardRows(sh.albums.Bound(), size.cols)
	first := paging.Scrolled(sh.grid.top, cursor/size.cols, size.rows, gridRows) * size.cols
	cards := size.cols * size.rows
	spec := gridPanel(vw, sh, area.Width, first, cards, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	playing, _ := st.NowPlaying()
	rows := albumRows(sh, first, cards, cardBuilder(sh, &playing), pal)

	for i := range rows {
		box := layout.Rect{
			Col:    inside.Col + i%size.cols*(albumCardBoxWidth+albumCardGap),
			Row:    inside.Row + i/size.cols*albumCardHeight,
			Width:  albumCardBoxWidth,
			Height: albumCardHeight,
		}

		if len(rows[i].Note) > 0 {
			drawAlbumCardNote(cv, &box, inside.Col+inside.Width, rows[i].Note)

			continue
		}

		styles := albumCardStyles(&rows[i], pal)
		if first+i == cursor {
			focusAlbumCard(cv, &box, &styles, pal)
		}

		album, _ := sh.albums.Row(first + i)
		cover := vw.artwork.Cover(album.Source, album.Ref, cardTile(), pal.Theme.Color(theme.Background))

		drawAlbumCard(cv, &box, &rows[i], &styles, cover, pal)
		cv.Mark(box.Col, box.Row, box.Width, box.Height, gridCardZone{index: first + i})
	}

	markAlbumsBorder(cv, area, &spec)
	drawAlbumMenus(cv, area, &spec, vw, pal)
}

// gridPanel describes the panel borders while the grid shows: the list's borders, with the grid
// toggle active and the range counted in cards.
//
// Parameters:
//   - vw: the TUI state, which holds the menus.
//   - sh: the shelf, which holds the rows and the name of their source.
//   - width: the width of the panel, including its border.
//   - first: the first visible card, from zero.
//   - visible: how many cards fit.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel's title, count, toolbar, menus and footer.
func gridPanel(vw *view, sh *shelf, width, first, visible int, pal *style.Palette) style.Panel {
	spec := albumsPanel(vw, sh, width, first, visible, pal)

	spec.Toolbar = []style.Segment{
		{Style: pal.Style(theme.TextMuted, theme.SurfaceAlt, false), Text: " " + listIcon + " List "},
		{Style: pal.Style(theme.AccentFg, theme.Accent, true), Text: " " + gridIcon + " Grid "},
	}

	return spec
}

// drawAlbumCard draws one album card: the album's cover over the art placeholder, then the
// title, the artist and the year below it. The playing album's title follows the playing marker.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the card, including the cells of its outline.
//   - data: the album's table row, whose cells are the title, the artist and the year.
//   - styles: the styles of the card's lines, as albumCardStyles and focusAlbumCard leave them.
//   - cover: the album's cover, or nil while the placeholder shows.
//   - pal: the styles to draw with.
func drawAlbumCard(
	cv *canvas.Canvas, box *layout.Rect, data *table.Row, styles *table.Styles, cover *artwork.Tile, pal *style.Palette,
) {
	col, row := box.Col+1, box.Row+albumCardTitleRow
	titleCol, titleWidth := col, albumCardWidth

	cv.Fill(col, box.Row+1, albumCardWidth, albumCardArtRows, pal.Art)

	art := layout.Rect{Col: col, Row: box.Row + 1, Width: albumCardWidth, Height: albumCardArtRows}
	artwork.DrawTile(cv, &art, cover)

	if data.Playing {
		cv.Text(col, row, style.GlyphPlaying+" ", styles.Marker, playingMarkCells)

		titleCol, titleWidth = col+playingMarkCells, albumCardWidth-playingMarkCells
	}

	title := canvas.Fit(albumCardCell(data, cellTitle), titleWidth)
	artist := canvas.Fit(albumCardCell(data, cellArtist), albumCardWidth)
	year := canvas.Fit(albumCardCell(data, cellYear), albumCardWidth)

	cv.Text(titleCol, row, title, styles.Primary, titleWidth)
	cv.Text(col, row+1, artist, styles.Secondary, albumCardWidth)
	cv.Text(col, row+albumCardTextRows-1, year, styles.Other, albumCardWidth)
}

// focusAlbumCard draws the outline around the card under the cursor and gives its title the accent,
// which takes the place of the playing color while the playing marker keeps it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the card, including the cells of its outline.
//   - styles: the styles of the card's lines, whose title style it changes.
//   - pal: the styles to draw with.
func focusAlbumCard(cv *canvas.Canvas, box *layout.Rect, styles *table.Styles, pal *style.Palette) {
	style.DrawRoundBox(cv, box, pal.Style(theme.BorderFocus, theme.Background, false), pal.Style(
		theme.Text, theme.Background, false,
	))

	styles.Primary = pal.Style(theme.Accent, theme.Background, true)
}

// drawAlbumCardNote draws a loading or failure note in place of a card, from the card's first text
// cell on its top row, so the note for the first card sits on the panel's first row as the
// list's does. The cards after it stay blank, so the note may run past its card, up to the
// inside of the panel.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the card the note takes the place of.
//   - end: the column just right of the panel's inside.
//   - note: the segments of the note.
func drawAlbumCardNote(cv *canvas.Canvas, box *layout.Rect, end int, note []style.Segment) {
	col := box.Col + 1

	for _, seg := range note {
		if col >= end {
			return
		}

		col += cv.Text(col, box.Row, seg.Text, seg.Style, end-col)
	}
}

// albumCardStyles returns the styles of a card's lines away from the cursor: the title in the
// primary style, the artist in the secondary one and the year in the other one.
//
// Parameters:
//   - data: the album's table row, whose playing flag brightens the title and whose pending
//     flag dims it.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Styles: the card's styles.
func albumCardStyles(data *table.Row, pal *style.Palette) table.Styles {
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
		Marker:    pal.Style(theme.Playing, theme.Background, false),
		Favorite:  pal.Style(theme.Accent, theme.Background, false),
	}
}

// albumCardCell returns one of a card's table cells.
//
// Parameters:
//   - data: the album's table row.
//   - i: the place of the cell.
//
// Returns:
//   - string: the cell, or "" when the row has no such cell, as a row still loading does.
func albumCardCell(data *table.Row, i int) string {
	if i >= len(data.Cells) {
		return ""
	}

	return data.Cells[i]
}
