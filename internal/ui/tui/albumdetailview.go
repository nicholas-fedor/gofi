// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Album detail layout inside the panel, from the design board. Rows count from the first row
// inside the border, and columns from the first column inside it.
const (
	// detailArtInset is the row and column of the cover art's top left cell.
	detailArtInset = 1
	// detailArtCols is the width of the cover art in cells.
	detailArtCols = 16
	// detailArtRows is the height of the cover art in rows, two pixels each.
	detailArtRows = 8
	// detailInfoGap is the space between the cover art and the album's text.
	detailInfoGap = 3
	// detailInfoCol is the column of the album's text, right of the cover art.
	detailInfoCol = detailArtInset + detailArtCols + detailInfoGap
	// detailTitleRow is the row of the album title and the back hint.
	detailTitleRow = 1
	// detailArtistRow is the row of the album artist.
	detailArtistRow = 2
	// detailMetaRow is the row of the year, the genre, the track count and the length.
	detailMetaRow = 4
	// detailFormatRow is the row of the format the album's tracks share.
	detailFormatRow = 5
	// detailButtonsRow is the row of the Play, Shuffle and Add to queue buttons.
	detailButtonsRow = 7
	// detailButtonGap is the space between two buttons.
	detailButtonGap = 2
	// detailHeadRows is how many rows the cover art and the album's text take above the track
	// table.
	detailHeadRows = 10
	// detailNumberCol is the column of the track number, after the playing marker.
	detailNumberCol = 1
	// detailNumberWidth is the width of the track number column.
	detailNumberWidth = 3
	// detailTitleCol is the column of the track title, after the number and a gap.
	detailTitleCol = detailNumberCol + detailNumberWidth + layout.Margin
	// minDetailWidth is the narrowest inside of a panel the view draws in, which holds the
	// number, a title cell and the length. A narrower panel stays empty.
	minDetailWidth = detailTitleCol + 1 + layout.Margin + table.LengthWidth + 1
)

// Album detail copy.
const (
	// detailBackHint names the key that goes back to the album list.
	detailBackHint = "esc back"
	// detailMetaSeparator joins the parts of the meta row, which the board spaces wider than the
	// footer.
	detailMetaSeparator = "  ·  "
	// loadingTracksCopy follows style.GlyphLoading while an album's tracks load, in the album detail and
	// in the Artists view's Tracks column.
	loadingTracksCopy = " loading tracks"
	// detailAddGlyph starts the Add to queue button, as it starts Add source in the sidebar.
	detailAddGlyph = "+"
)

// drawAlbumDetail draws the album detail panel: the album's cover over the cover art placeholder,
// the title, artist and meta row, the buttons, and the track table with the cursor and the
// playing marker. The track count and length sit in the bottom border. A playlist's detail shows
// its thumbnail, its owner and its videos in the album's places, and the range of the videos that
// show in the bottom border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - detail: the view's state.
//   - st: the playback state, whose current item marks the track that plays when it comes from
//     the album's source.
//   - cover: the album's cover, or nil while the placeholder shows.
//   - marks: which tracks, and whether the album, are favorites.
//   - pal: the styles to draw with.
func drawAlbumDetail(
	cv *canvas.Canvas, area *layout.Rect, detail *albumDetailState, st *playback.State, cover *artwork.Tile,
	marks *favoriteMarks, pal *style.Palette,
) {
	spec := style.Panel{
		Title: detail.album.Title, Count: "", Footer: detailFooter(detail), Background: theme.Background,
		Toolbar: nil, Menus: nil, CountCells: 0, Dashes: 0, Focused: true,
	}

	if detail.playlist {
		spec.Footer = playlistFooter(detail, detailTrackRows(area.Height))
	}

	inner := style.DrawPanel(cv, area, &spec, pal)

	if inner.Width < minDetailWidth || inner.Height < detailHeadRows {
		return
	}

	artWidth := min(detailArtCols, inner.Width-detailArtInset)

	cv.Fill(inner.Col+detailArtInset, inner.Row+detailArtInset, artWidth, detailArtRows, pal.Art)
	artwork.DrawTile(cv, &layout.Rect{
		Col: inner.Col + detailArtInset, Row: inner.Row + detailArtInset, Width: artWidth, Height: detailArtRows,
	}, cover)
	drawDetailHead(cv, &inner, detail, marks, pal)

	if inner.Height <= detailHeadRows+table.HeaderRows {
		return
	}

	tracks := layout.Rect{
		Col: inner.Col, Row: inner.Row + detailHeadRows, Width: inner.Width, Height: inner.Height - detailHeadRows,
	}

	drawDetailTracks(cv, &tracks, detail, st, marks, pal)
}

// detailTrackRows returns how many tracks fit in an album detail panel.
//
// Parameters:
//   - height: the panel height in rows, including its border.
//
// Returns:
//   - int: the number of track rows, or 0 when none fit.
func detailTrackRows(height int) int {
	return max(height-style.BorderCells-detailHeadRows-table.HeaderRows, 0)
}

// drawDetailHead draws the album's text right of the cover art: the title with the back hint at
// the right edge, the artist, the meta row, the format row and the buttons. A click on the back
// hint goes back to the album list. Play and Shuffle play the album from its first track, Shuffle
// with shuffle turned on, and Add to queue adds the album.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inner: the inside of the panel.
//   - detail: the view's state.
//   - marks: whether the album is a favorite, which marks its title.
//   - pal: the styles to draw with.
func drawDetailHead(
	cv *canvas.Canvas, inner *layout.Rect, detail *albumDetailState, marks *favoriteMarks, pal *style.Palette,
) {
	col := inner.Col + detailInfoCol
	end := inner.Col + inner.Width - 1
	hint := detailHint(detail)
	hintCol := end - canvas.Width(hint)

	cv.Text(hintCol, inner.Row+detailTitleRow, hint, pal.Dim, -1)
	cv.Mark(end-canvas.Width(detailBackHint), inner.Row+detailTitleRow, canvas.Width(detailBackHint), 1,
		detailBackZone{})
	drawDetailTitle(cv, col, inner.Row+detailTitleRow, hintCol-layout.Margin-col, detail, marks, pal)
	cv.Text(col, inner.Row+detailArtistRow, canvas.Fit(detail.album.Artist, end-col), pal.Accent, -1)
	cv.Text(col, inner.Row+detailMetaRow, canvas.Fit(detailMeta(detail), end-col), pal.Muted, -1)

	encoding := format.Encoding(sharedFormat(detail.tracks))
	cv.Text(col, inner.Row+detailFormatRow, canvas.Fit(encoding, end-col), pal.Dim, -1)

	buttons := []style.Segment{
		{Style: pal.Style(theme.AccentFg, theme.Accent, true), Text: " " + style.GlyphPlay + " Play "},
		{Style: pal.Style(theme.Text, theme.SurfaceAlt, false), Text: " " + style.GlyphShuffle + " Shuffle "},
		{Style: pal.Style(theme.Text, theme.SurfaceAlt, false), Text: " " + detailAddGlyph + " Add to queue "},
	}

	tags := []any{detailPlayZone{shuffle: false}, detailPlayZone{shuffle: true}, detailAddZone{}}

	for i, button := range buttons {
		if col+canvas.Width(button.Text) > end {
			return
		}

		written := cv.Text(col, inner.Row+detailButtonsRow, button.Text, button.Style, -1)
		cv.Mark(col, inner.Row+detailButtonsRow, written, 1, tags[i])

		col += written + detailButtonGap
	}
}

// drawDetailTracks draws the header, the rule and the visible tracks. While the tracks load, or
// after they failed to, one row says so. A click on a track selects it, and a double-click plays
// the album from it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the part of the panel the table takes.
//   - detail: the view's state.
//   - st: the playback state, which marks the playing track.
//   - marks: which tracks are favorites.
//   - pal: the styles to draw with.
func drawDetailTracks(
	cv *canvas.Canvas, area *layout.Rect, detail *albumDetailState, st *playback.State, marks *favoriteMarks,
	pal *style.Palette,
) {
	numbers := detail.numbers()
	tbl := detailTable(area, detail, numbers)

	header := pal.Style(theme.TextMuted, theme.Background, true)

	for _, col := range tbl.Columns {
		title := canvas.Fit(col.Title, col.Width)

		start := col.Col
		if col.AlignRight {
			start += col.Width - canvas.Width(title)
		}

		cv.Text(start, area.Row, title, header, -1)
	}

	// The rule leaves the last inside cell free, as the design does.
	style.DrawRule(cv, area.Col, area.Row+1, area.Width-1, pal.Border)

	first := area.Row + table.HeaderRows

	if note := detailNote(detail, pal); note != nil {
		table.DrawNote(cv, tbl.Columns[1].Col, first, note)

		return
	}

	playing, _ := st.CurrentItem()
	visible := area.Height - table.HeaderRows
	offset := paging.Scrolled(detail.pos.Offset, detail.pos.Cursor, visible, len(detail.tracks))

	for i := range visible {
		at := offset + i
		if at >= len(detail.tracks) {
			return
		}

		row := first + i
		data := detailRow(detail, at, numbers[at], &playing)

		data.Favorite = detail.marked(at, marks)

		styles := detailTrackStyles(&data, pal)
		if at == detail.pos.Cursor {
			styles = detailCursorStyles(pal)
			cv.Fill(area.Col, row, area.Width-1, 1, styles.Primary)
			table.MarkCursor(cv, tbl.Columns[1].Col, row)
		}

		table.DrawRow(cv, row, &tbl, &data, &styles)
		cv.Mark(area.Col, row, area.Width-1, 1, detailRowZone{index: at})
	}
}

// detailNote returns the one row the detail shows in place of its tracks: that they failed to
// load, that they are loading, or that Favorites or Recently played holds nothing.
//
// Parameters:
//   - detail: the view's state.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil once tracks show.
func detailNote(detail *albumDetailState, pal *style.Palette) []style.Segment {
	switch {
	case detail.err != nil:
		return table.FailedRow(pal).Note
	case !detail.loaded:
		return []style.Segment{
			{Style: pal.Accent, Text: style.GlyphLoading},
			{Style: pal.Muted, Text: detailLoadingCopy(detail) + style.GlyphPending},
		}
	case len(detail.tracks) == 0 && detail.builtin() != "":
		return table.EmptyRow(builtinEmptyCopy(detail), pal).Note
	default:
		return nil
	}
}

// detailTrackTable lays out the track columns: the playing marker at the left edge, the track
// number right-aligned after it, the title, and the length ending one cell before the border. The
// number column widens for numbers longer than detailNumberWidth, such as 1-01 on an album of
// several discs, and then starts a cell further right, so a cell always parts the marker from the
// number, as the two-disc album board shows. The title moves right with the number's end.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - numbers: the numbers the tracks show, in album order.
//
// Returns:
//   - table.Table: the columns and the marker column, with no rows.
func detailTrackTable(area *layout.Rect, numbers []string) table.Table {
	width := detailNumberWidth
	for _, number := range numbers {
		width = max(width, canvas.Width(number))
	}

	numberCol := area.Col + detailNumberCol
	if width > detailNumberWidth {
		numberCol++
	}

	lengthCol := area.Col + area.Width - 1 - table.LengthWidth
	titleCol := numberCol + width + layout.Margin

	return table.Table{
		Columns: []table.Column{
			{Title: "#", Col: numberCol, Width: width, AlignRight: true},
			{Title: "Title", Col: titleCol, Width: lengthCol - layout.Margin - titleCol, AlignRight: false},
			{Title: table.LengthTitle, Col: lengthCol, Width: table.LengthWidth, AlignRight: true},
		},
		Rows:      nil,
		MarkerCol: area.Col,
		Cursor:    0,
		Others:    table.MutedFrom,
	}
}

// detailTrackRow returns the table row of a track.
//
// Parameters:
//   - number: the number the track shows, such as 6 or 2-6.
//   - track: the track.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the number, title and length, marked when the item plays the track.
func detailTrackRow(number string, track *sources.Track, playing *playback.Item) table.Row {
	return table.Row{
		Cells:    []string{number, track.Title, trackLength(track.Duration)},
		Note:     nil,
		Playing:  detailPlays(playing, track),
		Pending:  false,
		Favorite: false,
	}
}

// detailPlays reports whether the current item is the track. A track two sources hold is marked
// only in the view of the source the item plays from.
//
// Parameters:
//   - item: the current item, or the zero item.
//   - track: the track of a table row.
//
// Returns:
//   - bool: whether the item comes from the track's source and has its Ref.
func detailPlays(item *playback.Item, track *sources.Track) bool {
	return item.Ref != "" && item.Source == track.Source && item.Ref == track.Ref
}

// detailTrackStyles returns the styles of a track row away from the cursor: a dim number, the
// title in the body text or the playing color, and a muted length. A row that cannot play, such
// as a gofi playlist's entry whose source is gone, is dim throughout.
//
// Parameters:
//   - data: the row, whose playing flag brightens the title and whose pending flag dims it.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Styles: the row's styles, by column.
func detailTrackStyles(data *table.Row, pal *style.Palette) table.Styles {
	title := pal.Text
	if data.Playing {
		title = pal.Style(theme.Playing, theme.Background, true)
	}

	favorite := pal.Style(theme.Accent, theme.Background, false)

	if data.Pending {
		return table.Styles{Primary: pal.Dim, Secondary: pal.Dim, Other: pal.Dim, Marker: pal.Dim, Favorite: favorite}
	}

	return table.Styles{
		Primary:   pal.Dim,
		Secondary: title,
		Other:     pal.Muted,
		Marker:    pal.Style(theme.Playing, theme.Background, false),
		Favorite:  favorite,
	}
}

// detailCursorStyles returns the styles of the track row under the cursor, with the title bold.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Styles: the row's styles, by column.
func detailCursorStyles(pal *style.Palette) table.Styles {
	return table.Styles{
		Primary: pal.Cursor, Secondary: pal.CursorBold, Other: pal.Cursor, Marker: pal.Cursor, Favorite: pal.Cursor,
	}
}
