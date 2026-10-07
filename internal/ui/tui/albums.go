// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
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
	// albumFixed is the width taken by everything but the album and artist columns: the
	// borders, the marker, year, length, the source pill and the gaps between them.
	albumFixed = 30
	// albumGaps is the space after the album and after the artist column.
	albumGaps = 4
	// albumShareNum and albumShareDen give the album column four sevenths of the flexible width.
	albumShareNum = 4
	// albumShareDen is the denominator of the album column's share.
	albumShareDen = 7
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
	// pillGap is the space between the length and the source pill.
	pillGap = 2
	// listIcon is the list view toggle icon.
	listIcon = "≡"
	// gridIcon is the grid view toggle icon.
	gridIcon = "▦"
)

// albumTable lays out albums as a table for a panel whose inside is area.
//
// Parameters:
//   - area: the inside of the panel.
//   - albums: the albums to show.
//   - st: the playback state, which marks the playing album.
//   - pos: the cursor and scroll position.
//
// Returns:
//   - table: the table to draw.
func albumTable(area *rect, albums []library.Album, st *playback.State, pos *list) table {
	flex := area.width + borderCells - albumFixed
	albumSpan := (flex - albumGaps) * albumShareNum / albumShareDen
	artistSpan := flex - albumGaps - albumSpan

	// The album and artist keep together on the left, and the right columns keep to the right
	// edge, so extra width on wide windows goes between the artist and the year.
	albumWidth, artistWidth := min(albumSpan, albumMaxWidth), min(artistSpan, artistMaxWidth)

	albumCol := area.col + margin
	artistCol := albumCol + albumWidth + margin
	yearCol := albumCol + albumSpan + margin + artistSpan + margin
	lengthCol := yearCol + yearWidth + lengthGap

	playing, _ := current(st)

	rows := make([]tableRow, 0, len(albums))
	for i := range albums {
		album := &albums[i]

		rows = append(rows, tableRow{
			pill:    sourceLabel(album.Source),
			cells:   []string{album.Title, album.Artist, yearText(album.Year), albumLength(album.Duration)},
			playing: playing.Album == album.Title && playing.Artist == album.Artist,
		})
	}

	return table{
		columns: []column{
			{title: "Album", col: albumCol, width: albumWidth, alignRight: false},
			{title: "Artist", col: artistCol, width: artistWidth, alignRight: false},
			{title: "Year", col: yearCol, width: yearWidth, alignRight: false},
			{title: "Length", col: lengthCol, width: lengthWidth, alignRight: true},
		},
		rows:      rows,
		markerCol: area.col,
		pillCol:   lengthCol + lengthWidth + pillGap,
		offset:    pos.offset,
		cursor:    pos.cursor,
	}
}

// albumsPanel describes the Albums panel borders.
//
// Parameters:
//   - total: the number of albums.
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - pal: the styles to draw with.
//
// Returns:
//   - panelSpec: the panel's title, toolbar, menus and footer.
func albumsPanel(total, first, visible int, pal *palette) panelSpec {
	return panelSpec{
		title:  tabAlbums.title(),
		count:  thousands(total),
		footer: rangeText(first, visible, total),
		toolbar: []segment{
			{style: pal.style(theme.AccentFg, theme.Accent, true), text: " " + listIcon + " List "},
			{style: pal.style(theme.TextMuted, theme.SurfaceAlt, false), text: " " + gridIcon + " Grid "},
		},
		menus: []segment{
			{style: pal.style(theme.TextDim, theme.Background, false), text: "sort "},
			{style: pal.style(theme.TextMuted, theme.Background, false), text: "Recently added ▾"},
		},
		focused: true,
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

// rangeText describes the visible rows as "1–14 of 1,284".
//
// Parameters:
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - total: the number of rows.
//
// Returns:
//   - string: the range, or "" when there are no rows.
func rangeText(first, visible, total int) string {
	if total == 0 {
		return ""
	}

	last := min(first+visible, total)

	return fmt.Sprintf("%s–%s of %s", thousands(first+1), thousands(last), thousands(total))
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
