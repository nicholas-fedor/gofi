// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Album table columns of the widest panels, from the 200x50 board.
const (
	// genreAlbumWidth is the width of the album column once the genre column shows.
	genreAlbumWidth = 42
	// genreArtistWidth is the width of the artist column once the genre column shows.
	genreArtistWidth = 34
	// genreMinWidth is the least width of the genre column, which shows only with that much room:
	// the 200x50 board's widest genre, Instrumental hip hop, and a cell.
	genreMinWidth = 21
	// addedWidth is the width of the added time column, which holds yesterday and 11 mo ago.
	addedWidth = 9
	// cellAdded is the added time's place in an album's table cells, after the genre.
	cellAdded = 6
)

// Relative times of the added time column, from the 200x50 board.
const (
	// hoursPerDay is the hours in a day.
	hoursPerDay = 24
	// daysPerWeek is the days in a week.
	daysPerWeek = 7
	// monthsPerYear is the months in a year.
	monthsPerYear = 12
	// daysPerYear is the days in a year, which months divide into twelve equal parts.
	daysPerYear = 365
	// justNowCopy is the added time of an album added less than an hour ago, or at a time past
	// the clock's.
	justNowCopy = "just now"
	// yesterdayCopy is the added time of an album added a day ago.
	yesterdayCopy = "yesterday"
	// agoCopy follows the count and unit of an added time, as in 3 d ago.
	agoCopy = " ago"
)

// albumColumns lays out the columns of the Albums table across the inside of a panel. The year,
// the track count, the length and the added time keep to the right edge, each two cells from the
// next, and the last ends one cell before the border, as the rule below the header does. Wider
// panels add columns:
//   - Every panel shows the album, the artist, the year and the length. The album takes half the
//     width left of the year, up to albumMaxWidth, and the artist follows it, up to
//     artistMaxWidth.
//   - A wide panel adds the track count between the year and the length, which takes its room
//     from the artist.
//   - A panel with room for the album at genreAlbumWidth, the artist at genreArtistWidth and the
//     genre at genreMinWidth or more adds the genre after the artist and the added time after the
//     length. The genre takes the width the other columns leave.
//
// The columns are in the order of a row's cells: the album, the artist, the year, the length, the
// track count, the genre and the added time. A row's later cells show only once their column is
// added.
//
// Parameters:
//   - area: the inside of the panel.
//
// Returns:
//   - []column: the columns.
func albumColumns(area *layout.Rect) []column {
	// The last column ends one cell before the border, as the rule below the header does.
	right := area.Col + area.Width - 1
	if columns, ok := genreColumns(area, right); ok {
		return columns
	}

	lengthCol := right - lengthWidth
	yearCol := lengthCol - lengthGap - yearWidth

	albumCol := area.Col + layout.Margin
	albumWidth := min((yearCol-albumCol)/layout.Halves, albumMaxWidth)
	artistCol := albumCol + albumWidth + layout.Margin

	columns := []column{{title: "Album", col: albumCol, width: albumWidth, alignRight: false}}

	var tracks []column

	if wide(area.Width + style.BorderCells) {
		tracksCol := lengthCol - lengthGap - tracksWidth

		yearCol = tracksCol - lengthGap - yearWidth
		tracks = []column{{title: "Trk", col: tracksCol, width: tracksWidth, alignRight: true}}
	}

	artistWidth := min(yearCol-layout.Margin-artistCol, artistMaxWidth)

	columns = append(columns,
		column{title: "Artist", col: artistCol, width: artistWidth, alignRight: false},
		column{title: "Year", col: yearCol, width: yearWidth, alignRight: false},
		column{title: lengthTitle, col: lengthCol, width: lengthWidth, alignRight: true},
	)

	return append(columns, tracks...)
}

// genreColumns lays out the columns of a panel with room for the genre, as albumColumns
// describes: the album and the artist at their fixed widths, the genre after them, and the
// year, the track count, the length and the added time at the right edge.
//
// Parameters:
//   - area: the inside of the panel.
//   - right: the column just right of the last value.
//
// Returns:
//   - []column: the columns, in the order of a row's cells.
//   - bool: whether the genre has genreMinWidth cells or more, so the columns show.
func genreColumns(area *layout.Rect, right int) ([]column, bool) {
	addedCol := right - addedWidth
	lengthCol := addedCol - lengthGap - lengthWidth
	tracksCol := lengthCol - lengthGap - tracksWidth
	yearCol := tracksCol - lengthGap - yearWidth

	albumCol := area.Col + layout.Margin
	artistCol := albumCol + genreAlbumWidth + layout.Margin
	genreCol := artistCol + genreArtistWidth + layout.Margin

	genreWidth := yearCol - lengthGap - genreCol
	if genreWidth < genreMinWidth {
		return nil, false
	}

	return []column{
		{title: "Album", col: albumCol, width: genreAlbumWidth, alignRight: false},
		{title: "Artist", col: artistCol, width: genreArtistWidth, alignRight: false},
		{title: "Year", col: yearCol, width: yearWidth, alignRight: false},
		{title: lengthTitle, col: lengthCol, width: lengthWidth, alignRight: true},
		{title: "Trk", col: tracksCol, width: tracksWidth, alignRight: true},
		{title: "Genre", col: genreCol, width: genreWidth, alignRight: false},
		{title: "Added", col: addedCol, width: addedWidth, alignRight: true},
	}, true
}

// addedText describes how long ago an album was added, as the added time column shows it, in
// whole units: just now under an hour, then hours (2 h ago), yesterday from a day, days (3 d
// ago) from two, weeks (1 wk ago) from seven, months (1 mo ago) from a twelfth of a year, and
// years (1 yr ago) from a year. A time past now reads just now. Each unit is a fixed length of
// time, so the text never depends on the time zone.
//
// Parameters:
//   - added: when the album was added, or the zero time when unknown.
//   - now: the time to count from, or the zero time where the column does not show.
//
// Returns:
//   - string: the text, or "" when either time is the zero time.
func addedText(added, now time.Time) string {
	if added.IsZero() || now.IsZero() {
		return ""
	}

	age := now.Sub(added)
	days := int(age / (hoursPerDay * time.Hour))

	switch {
	case age < time.Hour:
		return justNowCopy
	case days < 1:
		return strconv.Itoa(int(age/time.Hour)) + " h" + agoCopy
	case days == 1:
		return yesterdayCopy
	case days < daysPerWeek:
		return strconv.Itoa(days) + " d" + agoCopy
	case days*monthsPerYear < daysPerYear:
		return strconv.Itoa(days/daysPerWeek) + " wk" + agoCopy
	case days < daysPerYear:
		return strconv.Itoa(days*monthsPerYear/daysPerYear) + " mo" + agoCopy
	default:
		return strconv.Itoa(days/daysPerYear) + " yr" + agoCopy
	}
}
