// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
	detailTitleCol = detailNumberCol + detailNumberWidth + margin
	// minDetailWidth is the narrowest inside of a panel the view draws in, which holds the
	// number, a title cell and the length. A narrower panel stays empty.
	minDetailWidth = detailTitleCol + 1 + margin + lengthWidth + 1
)

// Album detail copy.
const (
	// detailBackHint names the key that goes back to the album list.
	detailBackHint = "esc back"
	// detailMetaSeparator joins the parts of the meta row, which the board spaces wider than the
	// footer.
	detailMetaSeparator = "  ·  "
	// loadingTracksCopy follows glyphLoading while an album's tracks load, in the album detail and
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
	cv *canvas.Canvas, area *rect, detail *albumDetailState, st *playback.State, cover *artTile,
	marks *favoriteMarks, pal *palette,
) {
	spec := panelSpec{
		title: detail.album.Title, count: "", footer: detailFooter(detail), background: theme.Background,
		toolbar: nil, menus: nil, countCells: 0, dashes: 0, focused: true,
	}

	if detail.playlist {
		spec.footer = playlistFooter(detail, detailTrackRows(area.height))
	}

	inner := drawPanel(cv, area, &spec, pal)

	if inner.width < minDetailWidth || inner.height < detailHeadRows {
		return
	}

	artWidth := min(detailArtCols, inner.width-detailArtInset)

	cv.Fill(inner.col+detailArtInset, inner.row+detailArtInset, artWidth, detailArtRows, pal.art)
	drawArtTile(cv, &rect{
		col: inner.col + detailArtInset, row: inner.row + detailArtInset, width: artWidth, height: detailArtRows,
	}, cover)
	drawDetailHead(cv, &inner, detail, marks, pal)

	if inner.height <= detailHeadRows+headerRows {
		return
	}

	tracks := rect{
		col: inner.col, row: inner.row + detailHeadRows, width: inner.width, height: inner.height - detailHeadRows,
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
	return max(height-borderCells-detailHeadRows-headerRows, 0)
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
func drawDetailHead(cv *canvas.Canvas, inner *rect, detail *albumDetailState, marks *favoriteMarks, pal *palette) {
	col := inner.col + detailInfoCol
	end := inner.col + inner.width - 1
	hint := detailHint(detail)
	hintCol := end - canvas.Width(hint)

	cv.Text(hintCol, inner.row+detailTitleRow, hint, pal.dim, -1)
	cv.Mark(end-canvas.Width(detailBackHint), inner.row+detailTitleRow, canvas.Width(detailBackHint), 1,
		detailBackZone{})
	drawDetailTitle(cv, col, inner.row+detailTitleRow, hintCol-margin-col, detail, marks, pal)
	cv.Text(col, inner.row+detailArtistRow, canvas.Fit(detail.album.Artist, end-col), pal.accent, -1)
	cv.Text(col, inner.row+detailMetaRow, canvas.Fit(detailMeta(detail), end-col), pal.muted, -1)
	cv.Text(col, inner.row+detailFormatRow, canvas.Fit(formatText(sharedFormat(detail.tracks)), end-col), pal.dim, -1)

	buttons := []segment{
		{style: pal.style(theme.AccentFg, theme.Accent, true), text: " " + glyphPlay + " Play "},
		{style: pal.style(theme.Text, theme.SurfaceAlt, false), text: " " + glyphShuffle + " Shuffle "},
		{style: pal.style(theme.Text, theme.SurfaceAlt, false), text: " " + detailAddGlyph + " Add to queue "},
	}

	tags := []any{detailPlayZone{shuffle: false}, detailPlayZone{shuffle: true}, detailAddZone{}}

	for i, button := range buttons {
		if col+canvas.Width(button.text) > end {
			return
		}

		written := cv.Text(col, inner.row+detailButtonsRow, button.text, button.style, -1)
		cv.Mark(col, inner.row+detailButtonsRow, written, 1, tags[i])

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
	cv *canvas.Canvas, area *rect, detail *albumDetailState, st *playback.State, marks *favoriteMarks, pal *palette,
) {
	numbers := detail.numbers()
	tbl := detailTable(area, detail, numbers)

	header := pal.style(theme.TextMuted, theme.Background, true)

	for _, col := range tbl.columns {
		title := canvas.Fit(col.title, col.width)

		start := col.col
		if col.alignRight {
			start += col.width - canvas.Width(title)
		}

		cv.Text(start, area.row, title, header, -1)
	}

	// The rule leaves the last inside cell free, as the design does.
	drawRule(cv, area.col, area.row+1, area.width-1, pal.border)

	first := area.row + headerRows

	if note := detailNote(detail, pal); note != nil {
		drawNote(cv, tbl.columns[1].col, first, note)

		return
	}

	playing := queued(st)
	visible := area.height - headerRows
	offset := scrolled(detail.pos.offset, detail.pos.cursor, visible, len(detail.tracks))

	for i := range visible {
		at := offset + i
		if at >= len(detail.tracks) {
			return
		}

		row := first + i
		data := detailRow(detail, at, numbers[at], &playing)

		data.favorite = detail.marked(at, marks)

		styles := detailTrackStyles(&data, pal)
		if at == detail.pos.cursor {
			styles = detailCursorStyles(pal)
			cv.Fill(area.col, row, area.width-1, 1, styles.primary)
			markCursor(cv, tbl.columns[1].col, row)
		}

		drawTableRow(cv, row, &tbl, &data, &styles)
		cv.Mark(area.col, row, area.width-1, 1, detailRowZone{index: at})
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
//   - []segment: the note, or nil once tracks show.
func detailNote(detail *albumDetailState, pal *palette) []segment {
	switch {
	case detail.err != nil:
		return failedRow(pal).note
	case !detail.loaded:
		return []segment{
			{style: pal.accent, text: glyphLoading},
			{style: pal.muted, text: detailLoadingCopy(detail) + glyphPending},
		}
	case len(detail.tracks) == 0 && detail.builtin() != "":
		return emptyRow(builtinEmptyCopy(detail), pal).note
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
//   - table: the columns and the marker column, with no rows.
func detailTrackTable(area *rect, numbers []string) table {
	width := detailNumberWidth
	for _, number := range numbers {
		width = max(width, canvas.Width(number))
	}

	numberCol := area.col + detailNumberCol
	if width > detailNumberWidth {
		numberCol++
	}

	lengthCol := area.col + area.width - 1 - lengthWidth
	titleCol := numberCol + width + margin

	return table{
		columns: []column{
			{title: "#", col: numberCol, width: width, alignRight: true},
			{title: "Title", col: titleCol, width: lengthCol - margin - titleCol, alignRight: false},
			{title: lengthTitle, col: lengthCol, width: lengthWidth, alignRight: true},
		},
		rows:      nil,
		markerCol: area.col,
		cursor:    0,
		others:    mutedFrom,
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
//   - tableRow: the number, title and length, marked when the item plays the track.
func detailTrackRow(number string, track *sources.Track, playing *playback.Item) tableRow {
	return tableRow{
		cells:    []string{number, track.Title, trackLength(track.Duration)},
		note:     nil,
		playing:  detailPlays(playing, track),
		pending:  false,
		favorite: false,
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
//   - rowStyles: the row's styles, by column.
func detailTrackStyles(data *tableRow, pal *palette) rowStyles {
	title := pal.text
	if data.playing {
		title = pal.style(theme.Playing, theme.Background, true)
	}

	favorite := pal.style(theme.Accent, theme.Background, false)

	if data.pending {
		return rowStyles{primary: pal.dim, secondary: pal.dim, other: pal.dim, marker: pal.dim, favorite: favorite}
	}

	return rowStyles{
		primary:   pal.dim,
		secondary: title,
		other:     pal.muted,
		marker:    pal.style(theme.Playing, theme.Background, false),
		favorite:  favorite,
	}
}

// detailCursorStyles returns the styles of the track row under the cursor, with the title bold.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles, by column.
func detailCursorStyles(pal *palette) rowStyles {
	return rowStyles{
		primary: pal.cursor, secondary: pal.cursorBold, other: pal.cursor, marker: pal.cursor, favorite: pal.cursor,
	}
}
