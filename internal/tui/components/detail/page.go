// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Page is a detail panel as it draws: the cover and the text of its head, and the table of its
// tracks. The album detail draws its album as one, and the playlist detail its playlist.
type Page struct {
	// Cover is the cover, or nil while the placeholder shows.
	Cover *artwork.Tile
	// List holds the tracks, the cursor, and whether they loaded.
	List *List
	// Columns lays out the table's columns in the part of the panel the table takes, with no rows.
	Columns func(area *layout.Rect) table.Table
	// Row returns the table row of the track at a place, marked as a favorite where it is one.
	Row func(at int) table.Row
	// Title is the panel's title and the head's first line.
	Title string
	// Footer is the bottom border's text.
	Footer string
	// Picked follows the title in the top border, such as how many tracks the user picked, or is ""
	// for none.
	Picked string
	// Artist is the line below the title.
	Artist string
	// ArtistLink is what a click on the artist line hits, or nil when the line links nowhere.
	ArtistLink any
	// Meta is the meta row, such as the year, the genre, the track count and the length.
	Meta string
	// Mark ends the meta row after its separator, in text-dim, such as a playlist's read-only
	// mark, or is "" for none.
	Mark string
	// Encoding is the format the tracks share, as [caption.Encoding] names it.
	Encoding string
	// Hint names the keys of the detail at the right of the title row, ending with BackHint.
	Hint string
	// Loading follows style.GlyphLoading while the tracks load, such as [table.LoadingTracks].
	Loading string
	// Empty is the one row of a list that loaded empty, or "" for no row.
	Empty string
	// Favorite marks the title as a favorite's.
	Favorite bool
}

// Detail layout inside the panel, from the album detail board. Rows count from the first row
// inside the border, and columns from the first column inside it.
const (
	// artInset is the row and column of the cover art's top left cell.
	artInset = 1
	// artCols is the width of the cover art in cells.
	artCols = 16
	// artRows is the height of the cover art in rows, two pixels each.
	artRows = 8
	// infoGap is the space between the cover art and the album's text.
	infoGap = 3
	// infoCol is the column of the album's text, right of the cover art.
	infoCol = artInset + artCols + infoGap
	// titleRow is the row of the album title and the back hint.
	titleRow = 1
	// artistRow is the row of the album artist.
	artistRow = 2
	// metaRow is the row of the year, the genre, the track count and the length.
	metaRow = 4
	// formatRow is the row of the format the album's tracks share.
	formatRow = 5
	// buttonsRow is the row of the Play, Shuffle and Add to queue buttons.
	buttonsRow = 7
	// buttonGap is the space between two buttons.
	buttonGap = 2
	// headRows is how many rows the cover art and the album's text take above the track table.
	headRows = 10
	// numberCol is the column of the track number, after the playing marker.
	numberCol = 1
	// numberWidth is the width of the track number column.
	numberWidth = 3
	// titleCol is the column of the track title, after the number and a gap.
	titleCol = numberCol + numberWidth + layout.Margin
	// minWidth is the narrowest inside of a panel a detail draws in, which holds the number, a
	// title cell and the length. The detail draws nothing inside a narrower panel.
	minWidth = titleCol + 1 + layout.Margin + table.LengthWidth + 1
)

// Detail copy.
const (
	// BackHint names the key that goes back to the list the detail opened from.
	BackHint = "esc back"
	// addGlyph starts the Add to queue button, as it starts Add source in the sidebar.
	addGlyph = "+"
)

// DrawPage draws a detail panel:
//   - the cover over the cover art placeholder.
//   - the title, artist and meta row.
//   - the buttons.
//   - the track table with the cursor and the playing marker.
//
// The footer is in the bottom border. A click on a track selects it, and a double-click plays
// from it. The buttons play or add the tracks, and the back hint goes back.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - page: what the panel shows.
//   - pal: the styles to draw with.
func DrawPage(cv *canvas.Canvas, area *layout.Rect, page *Page, pal *style.Palette) {
	spec := style.Panel{
		Title: page.Title, Count: "",
		Picked: page.Picked, Footer: page.Footer, Background: theme.Background, Toolbar: nil, Menus: nil,
		CountCells: 0, Dashes: 0, Focused: true,
	}

	inner := style.DrawPanel(cv, area, &spec, pal)

	if inner.Width < minWidth || inner.Height < headRows {
		return
	}

	art := layout.Rect{
		Col: inner.Col + artInset, Row: inner.Row + artInset, Width: min(artCols, inner.Width-artInset),
		Height: artRows,
	}

	artwork.DrawCover(cv, &art, page.Cover, pal)
	drawHead(cv, &inner, page, pal)

	if inner.Height <= headRows+table.HeaderRows {
		return
	}

	tracks := layout.Rect{
		Col: inner.Col, Row: inner.Row + headRows, Width: inner.Width, Height: inner.Height - headRows,
	}

	drawTracks(cv, &tracks, page, pal)
}

// drawHead draws the text right of the cover art: the title with the hint at the right edge, the
// artist, the meta row, the format row and the buttons. A click on the back hint goes back, and one
// on the artist hits the page's ArtistLink. Play
// and Shuffle play from the first track, Shuffle with shuffle turned on. Add to queue adds every
// track.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inner: the inside of the panel.
//   - page: what the panel shows.
//   - pal: the styles to draw with.
func drawHead(cv *canvas.Canvas, inner *layout.Rect, page *Page, pal *style.Palette) {
	col := inner.Col + infoCol
	end := inner.Col + inner.Width - 1
	hintCol := end - canvas.Width(page.Hint)

	cv.Text(hintCol, inner.Row+titleRow, page.Hint, pal.Dim, -1)
	cv.MarkHover(end-canvas.Width(BackHint), inner.Row+titleRow, canvas.Width(BackHint), 1, BackZone{})
	drawTitle(cv, col, inner.Row+titleRow, hintCol-layout.Margin-col, page, pal)

	written := cv.Text(col, inner.Row+artistRow, canvas.Fit(page.Artist, end-col), pal.Accent, -1)
	if page.ArtistLink != nil && written > 0 {
		cv.MarkHover(col, inner.Row+artistRow, written, 1, page.ArtistLink)
	}

	drawMeta(cv, col, inner.Row+metaRow, end-col, page, pal)
	cv.Text(col, inner.Row+formatRow, canvas.Fit(page.Encoding, end-col), pal.Dim, -1)

	buttons := []style.Segment{
		{Style: pal.Style(theme.AccentFg, theme.Accent, true), Text: " " + style.GlyphPlay + " Play "},
		{Style: pal.Style(theme.Text, theme.SurfaceAlt, false), Text: " " + style.GlyphShuffle + " Shuffle "},
		{Style: pal.Style(theme.Text, theme.SurfaceAlt, false), Text: " " + addGlyph + " Add to queue "},
	}

	tags := []any{PlayZone{Shuffle: false}, PlayZone{Shuffle: true}, AddZone{}}

	for i, button := range buttons {
		if col+canvas.Width(button.Text) > end {
			return
		}

		written := cv.Text(col, inner.Row+buttonsRow, button.Text, button.Style, -1)
		cv.MarkHover(col, inner.Row+buttonsRow, written, 1, tags[i])

		col += written + buttonGap
	}
}

// drawTitle draws the title of a detail, followed by the favorite's mark a space after it in the
// accent when the page marks it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the title's first column.
//   - row: the title's row.
//   - width: the most cells the title and its mark take.
//   - page: what the panel shows.
//   - pal: the styles to draw with.
func drawTitle(cv *canvas.Canvas, col, row, width int, page *Page, pal *style.Palette) {
	if !page.Favorite {
		cv.Text(col, row, canvas.Fit(page.Title, width), pal.Title, -1)

		return
	}

	written := cv.Text(col, row, canvas.Fit(page.Title, width-layout.Margin), pal.Title, -1)
	cv.Text(col+written+1, row, style.GlyphFavorite, pal.Accent, 1)
}

// drawMeta draws a detail's meta row in text-muted, then its mark in text-dim.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the row's first column.
//   - row: the canvas row.
//   - width: the most cells the row may take.
//   - page: the page, whose meta and mark show.
//   - pal: the styles to draw with.
func drawMeta(cv *canvas.Canvas, col, row, width int, page *Page, pal *style.Palette) {
	line := page.Meta
	if line != "" && page.Mark != "" {
		line += MetaSeparator
	}

	written := cv.Text(col, row, canvas.Fit(line, width), pal.Muted, -1)
	cv.Text(col+written, row, canvas.Fit(page.Mark, width-written), pal.Dim, -1)
}

// Art returns the art tile of a detail's cover, which loads for the main panel's background.
//
// Parameters:
//   - source: the key of the source of the album or playlist the detail shows.
//   - ref: the album's or playlist's ref there.
//
// Returns:
//   - artwork.Want: the tile.
func Art(source, ref string) artwork.Want {
	return artwork.Want{
		Source: source, Album: ref, BG: theme.Background, Size: Tile(), Sized: false, Ahead: false,
	}
}

// Tile returns the size of the cover in a detail, from the album detail board. A panel too narrow
// for it shows its left part.
//
// Returns:
//   - artwork.TileSize: the size.
func Tile() artwork.TileSize {
	return artwork.TileSize{Cols: artCols, Rows: artRows}
}
