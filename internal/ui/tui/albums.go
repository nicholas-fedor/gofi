// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// list is the cursor and scroll position of one list.
type list struct {
	// cursor is the highlighted row.
	cursor int
	// offset is the first visible row.
	offset int
}

// Album table columns at the compact layout, from the design board.
const (
	// albumMaxWidth caps the album column on wide windows, as the 200x50 board does, so the
	// artist stays next to the album.
	albumMaxWidth = 38
	// artistMaxWidth caps the artist column on wide windows.
	artistMaxWidth = 30
	// firstYear is the earliest year shown. Earlier years come from broken tags.
	firstYear = 1000
	// yearWidth is the width of the year column.
	yearWidth = 4
	// lengthWidth is the width of the length column.
	lengthWidth = 6
	// lengthGap is the space between the year and the length.
	lengthGap = 2
	// listIcon is the list view toggle icon.
	listIcon = "≡"
	// gridIcon is the grid view toggle icon.
	gridIcon = "▦"
	// menuArrow marks a toolbar picker that opens a menu.
	menuArrow = " ▾"
	// sortLabel names the album order.
	sortLabel = "Recently added"
	// albumCountCells is how many cells the album count keeps free in the title: a space and
	// five characters, such as 1,046, as the boards show.
	albumCountCells = 6
)

// Rows of the Albums list that hold no album, from the design boards.
const (
	// glyphPending fills the album column of a row that is still loading.
	glyphPending = "…"
	// glyphLoading starts the row shown while the first page loads.
	glyphLoading = "◐"
	// glyphFailed starts the row shown where a page failed to load.
	glyphFailed = "×"
	// loadingCopy follows glyphLoading, before the name of the source.
	loadingCopy = " loading albums from "
	// failedCopy follows glyphFailed.
	failedCopy = " load failed"
	// refreshKey refreshes the active source from any tab, which also loads a failed listing again.
	refreshKey = "ctrl+r"
)

// albumTable lays out the visible albums as a table for a panel whose inside is area. The year
// and length keep to the right edge. The album takes half the width left of the year, and the
// artist follows it.
//
// Parameters:
//   - area: the inside of the panel.
//   - vw: the TUI state, which holds the albums and the name of their source.
//   - st: the playback state, which marks the playing album.
//   - pos: the cursor and the first visible row.
//   - pal: the styles of the rows that hold no album.
//
// Returns:
//   - table: the table to draw.
func albumTable(area *rect, vw *view, st *playback.State, pos *list, pal *palette) table {
	// The length ends one cell before the border, as the rule below the header does.
	lengthCol := area.col + area.width - 1 - lengthWidth
	yearCol := lengthCol - lengthGap - yearWidth

	albumCol := area.col + margin
	albumWidth := min((yearCol-albumCol)/halves, albumMaxWidth)
	artistCol := albumCol + albumWidth + margin
	artistWidth := min(yearCol-margin-artistCol, artistMaxWidth)

	playing, _ := current(st)

	return table{
		columns: []column{
			{title: "Album", col: albumCol, width: albumWidth, alignRight: false},
			{title: "Artist", col: artistCol, width: artistWidth, alignRight: false},
			{title: "Year", col: yearCol, width: yearWidth, alignRight: false},
			{title: "Length", col: lengthCol, width: lengthWidth, alignRight: true},
		},
		rows:      albumRows(vw, pos.offset, area.height-headerRows, &playing, pal),
		markerCol: area.col,
		cursor:    pos.cursor - pos.offset,
	}
}

// albumRows returns the visible rows of the album listing.
//
// A loaded album shows its row. An album still loading shows a dim ellipsis. While nothing has
// loaded, one row says the source is loading. After a failure, the first row that did not load
// says so, and the rows after it stay blank. Rows past the end of the listing stay blank.
//
// Parameters:
//   - vw: the TUI state, which holds the albums and the name of their source.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - playing: the current item, or the zero item, which marks the playing album.
//   - pal: the styles of the rows that hold no album.
//
// Returns:
//   - []tableRow: the rows, from the first visible one down.
func albumRows(vw *view, first, visible int, playing *playback.Item, pal *palette) []tableRow {
	win := vw.albums
	length, more := win.length()
	rows := make([]tableRow, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		album, ok := win.row(i)

		switch {
		case ok:
			rows = append(rows, albumRow(&album, playing))
		case i >= length && !more:
			return rows
		case win.err != nil:
			return append(rows, failedRow(pal))
		case length == 0:
			return append(rows, loadingRow(vw.source, pal))
		default:
			rows = append(rows, tableRow{cells: []string{glyphPending}, note: nil, playing: false, pending: true})
		}
	}

	return rows
}

// albumRow returns the table row of a loaded album.
//
// Parameters:
//   - album: the album.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - tableRow: the row, marked when the current item plays from the album.
func albumRow(album *sources.Album, playing *playback.Item) tableRow {
	return tableRow{
		cells:   []string{album.Title, album.Artist, yearText(album.Year), albumLength(album.Duration)},
		note:    nil,
		playing: isPlaying(playing, album),
		pending: false,
	}
}

// loadingRow returns the row shown while the first page of albums loads.
//
// Parameters:
//   - source: the display name of the source the albums load from.
//   - pal: the styles to draw with.
//
// Returns:
//   - tableRow: the row.
func loadingRow(source string, pal *palette) tableRow {
	return tableRow{cells: nil, note: []segment{
		{style: pal.style(theme.Accent, theme.Background, false), text: glyphLoading},
		{style: pal.style(theme.TextMuted, theme.Background, false), text: loadingCopy + source + glyphPending},
	}, playing: false, pending: false}
}

// failedRow returns the row shown where a page of albums failed to load.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - tableRow: the row, which names the key that loads the listing again.
func failedRow(pal *palette) tableRow {
	return tableRow{cells: nil, note: []segment{
		{style: pal.style(theme.Error, theme.Background, false), text: glyphFailed + failedCopy},
		{style: pal.style(theme.TextDim, theme.Background, false), text: separator},
		{style: pal.style(theme.TextMuted, theme.Background, false), text: refreshKey},
	}, playing: false, pending: false}
}

// isPlaying reports whether the current item comes from album. An album held by two sources
// is marked only in the list of the source the item plays from.
//
// Parameters:
//   - item: the current item, or the zero item.
//   - album: the album of a table row.
//
// Returns:
//   - bool: whether the item plays from album's source and belongs to it.
func isPlaying(item *playback.Item, album *sources.Album) bool {
	return item.Source == album.Source && item.Album == album.Title && item.Artist == album.Artist
}

// albumsPanel describes the Albums panel borders. The source picker takes the accent color while
// the source menu is open. The sort picker names the order of the listing: recently added for
// every album, and year for one artist's albums.
//
// Parameters:
//   - vw: the TUI state, which holds the albums and the name of their source.
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - pal: the styles to draw with.
//
// Returns:
//   - panelSpec: the panel's title, count, toolbar, menus and footer.
func albumsPanel(vw *view, first, visible int, pal *palette) panelSpec {
	picker := pal.style(theme.TextMuted, theme.Background, false)

	source := picker
	if vw.menu.open {
		source = pal.style(theme.Accent, theme.Background, false)
	}

	order := sortLabel
	if vw.artist.set() {
		order = yearLabel
	}

	length, _ := vw.albums.length()
	count := countText(vw.albums)

	return panelSpec{
		title:  tabAlbums.title(),
		count:  count,
		footer: rangeText(first, visible, length, count),
		toolbar: []segment{
			{style: pal.style(theme.AccentFg, theme.Accent, true), text: " " + listIcon + " List "},
			{style: pal.style(theme.TextMuted, theme.SurfaceAlt, false), text: " " + gridIcon + " Grid "},
		},
		menus: []segment{
			{style: source, text: vw.source + menuArrow},
			{style: pal.style(theme.TextDim, theme.Background, false), text: separator},
			{style: picker, text: order + menuArrow},
		},
		countCells: albumCountCells,
		focused:    true,
	}
}

// countText formats how many rows a listing holds, such as "1,046", or "500+" while more rows
// may follow the 500 loaded so far.
//
// Parameters:
//   - win: the listing.
//
// Returns:
//   - string: the count, or "" while nothing has loaded.
func countText[T any](win *window[T]) string {
	length, more := win.length()

	switch {
	case !more:
		return thousands(length)
	case length == 0:
		return ""
	default:
		return thousands(length) + "+"
	}
}

// yearText formats a year, or nothing when it is unknown or comes from a broken tag.
//
// Parameters:
//   - year: the year, or 0.
//
// Returns:
//   - string: the year, or "".
func yearText(year int) string {
	if year < firstYear {
		return ""
	}

	return strconv.Itoa(year)
}

// albumLength formats an album length as total minutes and seconds, such as "63:23".
//
// Parameters:
//   - length: the album length.
//
// Returns:
//   - string: the formatted length.
func albumLength(length time.Duration) string {
	minutes := int(length / time.Minute)
	seconds := int(length % time.Minute / time.Second)

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// rangeText describes the visible rows as "1–13 of 1,046". Rows past the known ones are left
// out of the range.
//
// Parameters:
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - length: how many rows are known.
//   - count: the listing's count, as countText formats it.
//
// Returns:
//   - string: the range, or "" when no rows are known.
func rangeText(first, visible, length int, count string) string {
	if length == 0 {
		return ""
	}

	last := min(first+visible, length)

	return fmt.Sprintf("%s–%s of %s", thousands(first+1), thousands(last), count)
}

// thousands formats n with commas between groups of three digits.
//
// Parameters:
//   - n: the number.
//
// Returns:
//   - string: the formatted number.
func thousands(n int) string {
	digits := strconv.Itoa(n)
	if n < 0 {
		return "-" + thousands(-n)
	}

	const group = 3

	out := make([]byte, 0, len(digits)+len(digits)/group)

	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%group == 0 {
			out = append(out, ',')
		}

		out = append(out, digits[i])
	}

	return string(out)
}
