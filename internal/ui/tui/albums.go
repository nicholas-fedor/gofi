// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// rowBuilder returns the table row of a loaded row of the Albums tab, an album or a playlist.
type rowBuilder func(album *sources.Album) tableRow

// Album table columns, from the 80x24, 120x36 and 200x50 design boards.
const (
	// albumMaxWidth caps the album column of a panel without the genre column, as the 120x36
	// board does, so the artist stays next to the album.
	albumMaxWidth = 38
	// artistMaxWidth caps the artist column of a panel without the genre column.
	artistMaxWidth = 30
	// firstYear is the earliest year shown. Earlier years come from broken tags.
	firstYear = 1000
	// yearWidth is the width of the year column.
	yearWidth = 4
	// tracksWidth is the width of the track count column, which wide panels add between the year
	// and the length.
	tracksWidth = 3
	// lengthWidth is the width of the length column.
	lengthWidth = 6
	// lengthTitle heads the length column of every table.
	lengthTitle = "Length"
	// lengthGap is the space between the year and the length.
	lengthGap = 2
	// listIcon is the list view toggle icon.
	listIcon = "≡"
	// gridIcon is the grid view toggle icon.
	gridIcon = "▦"
	// albumCountCells is how many cells the album count keeps free in the title: a space and
	// five characters, such as 1,046, as the boards show.
	albumCountCells = 6
)

// Rows of the Albums list that hold no album, from the design boards.
const (
	// loadingCopy follows style.GlyphLoading, before the name of the source.
	loadingCopy = " loading albums from "
	// failedCopy follows style.GlyphFailed.
	failedCopy = " load failed"
	// noAlbumsCopy is the one row of a listing that holds no albums. No board shows it.
	noAlbumsCopy = "No albums yet"
)

// albumTable lays out the visible albums of a shelf as a table for a panel whose inside is area,
// with the columns albumColumns gives it, or the visible playlists with the columns
// playlistColumns gives it on a shelf of playlists.
//
// Parameters:
//   - area: the inside of the panel.
//   - vw: the TUI state, which holds the clock and the Playlists view's source.
//   - sh: the shelf, which holds the rows and the name of their source.
//   - st: the playback state, which marks the playing album.
//   - pos: the cursor and the first visible row.
//   - pal: the styles of the rows that hold no album.
//
// Returns:
//   - table: the table to draw.
func albumTable(
	area *layout.Rect, vw *view, sh *shelf, st *playback.State, pos *paging.Position, pal *style.Palette,
) table {
	playing, _ := current(st)
	columns, build := albumLayout(area, vw, sh, &playing)

	return table{
		columns:   columns,
		rows:      albumRows(sh, pos.Offset, area.Height-headerRows, build, pal),
		markerCol: area.Col,
		cursor:    pos.Cursor - pos.Offset,
		others:    mutedFrom,
	}
}

// albumLayout returns the columns of a shelf's table and how it builds a loaded row: the
// playlists' on a shelf of playlists, and otherwise the albums', whose clock is read once, and
// only when the added time shows, each marked when it is a favorite.
//
// Parameters:
//   - area: the inside of the panel.
//   - vw: the TUI state, which holds the clock and the Playlists view's source.
//   - sh: the shelf, which says whether it holds playlists.
//   - playing: the current item, or the zero item, which marks the playing row.
//
// Returns:
//   - []column: the columns.
//   - rowBuilder: the row of a loaded album or playlist.
func albumLayout(area *layout.Rect, vw *view, sh *shelf, playing *playback.Item) ([]column, rowBuilder) {
	if sh.playlists {
		build := func(album *sources.Album) tableRow { return playlistRow(album, playing) }

		return playlistColumns(area, vw.lists.key), build
	}

	columns := albumColumns(area)

	var now time.Time

	if len(columns) > cellAdded {
		now = vw.now()
	}

	return columns, func(album *sources.Album) tableRow {
		row := albumRow(album, playing, now)

		row.favorite = vw.marks.is(albumMark(album))

		return row
	}
}

// albumRows returns the visible rows of a shelf's listing of albums or playlists.
//
// A loaded album shows its row. An album still loading shows a dim ellipsis. While nothing has
// loaded, one row says the source is loading. A list of gofi's own playlists that has loaded ends
// with the row that creates one. After a failure, the first row that did not load
// says so, and the rows after it stay blank. Rows past the end of the listing stay blank.
//
// Parameters:
//   - sh: the shelf, which holds the rows and the name of their source.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - build: the row of a loaded album, which marks the playing one.
//   - pal: the styles of the rows that hold no album.
//
// Returns:
//   - []tableRow: the rows, from the first visible one down.
func albumRows(sh *shelf, first, visible int, build rowBuilder, pal *style.Palette) []tableRow {
	win := sh.albums
	length, more := win.Length()
	rows := make([]tableRow, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		album, ok := win.Row(i)

		switch {
		case ok:
			rows = append(rows, build(&album))
		case i >= length && !more:
			return endRows(rows, sh, i == length, pal)
		case win.Err() != nil:
			return append(rows, failedRow(pal))
		case length == 0:
			return append(rows, loadingRow(loadingLead(sh), sh.source, pal))
		default:
			rows = append(rows, tableRow{
				cells: []string{style.GlyphPending}, note: nil, playing: false, pending: true, favorite: false,
			})
		}
	}

	return rows
}

// albumRow returns the table row of a loaded album, with its cells in the order albumColumns
// lays the columns out.
//
// Parameters:
//   - album: the album.
//   - playing: the current item, or the zero item.
//   - now: the time the added time counts from, or the zero time where it does not show.
//
// Returns:
//   - tableRow: the row, marked when the current item plays from the album.
func albumRow(album *sources.Album, playing *playback.Item, now time.Time) tableRow {
	return tableRow{
		cells: []string{
			album.Title, album.Artist, yearText(album.Year), albumLength(album.Duration), tracksText(album.Tracks),
			album.Genre, addedText(album.Added, now),
		},
		note:     nil,
		playing:  isPlaying(playing, album),
		pending:  false,
		favorite: false,
	}
}

// loadingRow returns the row shown while the first page of albums or playlists loads.
//
// Parameters:
//   - lead: the copy after the loading glyph, such as loadingCopy.
//   - source: the display name of the source the albums load from.
//   - pal: the styles to draw with.
//
// Returns:
//   - tableRow: the row.
func loadingRow(lead, source string, pal *style.Palette) tableRow {
	return tableRow{cells: nil, note: []style.Segment{
		{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: lead + source + style.GlyphPending},
	}, playing: false, pending: false, favorite: false}
}

// emptyRow returns the one row of a list that holds nothing: its note in text-dim.
//
// Parameters:
//   - note: the note, such as noAlbumsCopy.
//   - pal: the styles to draw with.
//
// Returns:
//   - tableRow: the row.
func emptyRow(note string, pal *style.Palette) tableRow {
	return tableRow{
		cells: nil, note: []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: note}},
		playing: false, pending: false, favorite: false,
	}
}

// failedRow returns the row shown where a page of albums failed to load.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - tableRow: the row, which names the key that loads the listing again.
func failedRow(pal *style.Palette) tableRow {
	return tableRow{cells: nil, note: []style.Segment{
		{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + failedCopy},
		{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: keymap.Refresh},
	}, playing: false, pending: false, favorite: false}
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

// countText formats how many rows a listing holds, such as "1,046", or "500+" while more rows
// may follow the 500 loaded so far.
//
// Parameters:
//   - win: the listing.
//
// Returns:
//   - string: the count, or "" while nothing has loaded.
func countText[T any](win *paging.Window[T]) string {
	length, more := win.Length()

	switch {
	case !more:
		return format.Thousands(length)
	case length == 0:
		return ""
	default:
		return format.Thousands(length) + "+"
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

// tracksText formats an album's track count, or nothing when it is unknown.
//
// Parameters:
//   - tracks: the track count, or 0.
//
// Returns:
//   - string: the count, or "".
func tracksText(tracks int) string {
	if tracks <= 0 {
		return ""
	}

	return strconv.Itoa(tracks)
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

	return fmt.Sprintf("%s–%s of %s", format.Thousands(first+1), format.Thousands(last), count)
}
