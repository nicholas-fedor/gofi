// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Album table columns of the widest panels, from the 200x50 board.
const (
	// genreAlbumWidth is the width of the album column once the genre column shows.
	genreAlbumWidth = 42
	// genreArtistWidth is the width of the artist column once the genre column shows.
	genreArtistWidth = 34
	// genreMinWidth is the least width of the genre column, which shows only with that much room.
	// It fits the 200x50 board's widest genre, Instrumental hip hop, and a cell.
	genreMinWidth = 21
	// addedWidth is the width of the added time column, which holds yesterday and 11 mo ago.
	addedWidth = 9
	// tracksWidth is the width of the track count column, which wide panels add between the year
	// and the length.
	tracksWidth = 3
)

// Places of an album's table cells, in the order of the columns.
const (
	// cellLength is the length's place, after the year.
	cellLength = 3
	// cellTracks is the track count's place, after the length.
	cellTracks = 4
	// cellGenre is the genre's place, after the track count.
	cellGenre = 5
	// cellAdded is the added time's place, after the genre.
	cellAdded = 6
)

// Rows of the Albums list that show no album, from the design boards.
const (
	// loadingCopy follows style.GlyphLoading, before the name of the source.
	loadingCopy = " loading albums from "
	// emptyCopy is the one row of a listing without albums. No board shows it.
	emptyCopy = "No albums yet"
)

// columnsOf lays out the columns of the Albums table across the inside of a panel. The year,
// the track count, the length and the added time keep to the right edge, each two cells from the
// next. The last ends one cell before the border, as the rule below the header does. Wider
// panels add columns:
//   - Every panel shows the album, the artist, the year and the length. The album takes half the
//     width left of the year, up to [table.AlbumMaxWidth]. The artist follows it, up to
//     [table.ArtistMaxWidth].
//   - A wide panel adds the track count between the year and the length, which takes its room
//     from the artist.
//   - A panel with room for the album at 42 cells, the artist at 34 cells and the genre at 21
//     cells or more adds the genre after the artist and the added time after the length. The
//     genre takes the width the other columns leave.
//
// The columns are in the order of a row's cells: the album, the artist, the year, the length, the
// track count, the genre and the added time. A row's later cells show only once their column is
// added.
//
// Parameters:
//   - area: the inside of the panel.
//
// Returns:
//   - []table.Column: the columns.
func columnsOf(area *layout.Rect) []table.Column {
	// The last column ends one cell before the border, as the rule below the header does.
	right := area.Col + area.Width - 1
	if columns, ok := genreColumns(area, right); ok {
		return columns
	}

	lengthCol := right - table.LengthWidth
	yearCol := lengthCol - table.LengthGap - table.YearWidth

	albumCol := area.Col + layout.Margin
	albumWidth := min((yearCol-albumCol)/layout.Halves, table.AlbumMaxWidth)
	artistCol := albumCol + albumWidth + layout.Margin

	columns := []table.Column{{Title: "Album", Col: albumCol, Width: albumWidth, AlignRight: false}}

	var tracks []table.Column

	if layout.Wide(area.Width + style.BorderCells) {
		tracksCol := lengthCol - table.LengthGap - tracksWidth

		yearCol = tracksCol - table.LengthGap - table.YearWidth
		tracks = []table.Column{{Title: "Trk", Col: tracksCol, Width: tracksWidth, AlignRight: true}}
	}

	artistWidth := min(yearCol-layout.Margin-artistCol, table.ArtistMaxWidth)

	columns = append(columns,
		table.Column{Title: "Artist", Col: artistCol, Width: artistWidth, AlignRight: false},
		table.Column{Title: "Year", Col: yearCol, Width: table.YearWidth, AlignRight: false},
		table.Column{Title: table.LengthTitle, Col: lengthCol, Width: table.LengthWidth, AlignRight: true},
	)

	return append(columns, tracks...)
}

// genreColumns lays out the columns of a panel with room for the album at 42 cells, the artist at
// 34 cells and the genre at 21 cells or more. The album and the artist take their fixed widths, and
// the genre follows them. The year, the track count, the length and the added time keep to the
// right edge.
//
// Parameters:
//   - area: the inside of the panel.
//   - right: the first column right of the last value.
//
// Returns:
//   - []table.Column: the columns, in the order of a row's cells.
//   - bool: whether the genre has 21 cells or more, which the columns need to show.
func genreColumns(area *layout.Rect, right int) ([]table.Column, bool) {
	addedCol := right - addedWidth
	lengthCol := addedCol - table.LengthGap - table.LengthWidth
	tracksCol := lengthCol - table.LengthGap - tracksWidth
	yearCol := tracksCol - table.LengthGap - table.YearWidth

	albumCol := area.Col + layout.Margin
	artistCol := albumCol + genreAlbumWidth + layout.Margin
	genreCol := artistCol + genreArtistWidth + layout.Margin

	genreWidth := yearCol - table.LengthGap - genreCol
	if genreWidth < genreMinWidth {
		return nil, false
	}

	return []table.Column{
		{Title: "Album", Col: albumCol, Width: genreAlbumWidth, AlignRight: false},
		{Title: "Artist", Col: artistCol, Width: genreArtistWidth, AlignRight: false},
		{Title: "Year", Col: yearCol, Width: table.YearWidth, AlignRight: false},
		{Title: table.LengthTitle, Col: lengthCol, Width: table.LengthWidth, AlignRight: true},
		{Title: "Trk", Col: tracksCol, Width: tracksWidth, AlignRight: true},
		{Title: "Genre", Col: genreCol, Width: genreWidth, AlignRight: false},
		{Title: "Added", Col: addedCol, Width: addedWidth, AlignRight: true},
	}, true
}

// albumRow returns the table row of a loaded album, with its cells in the order of the Albums
// table's columns: the album, the artist, the year, the length, the track count, the genre and the
// added time.
//
// Parameters:
//   - album: the album.
//   - playing: the current item, or the zero item.
//   - now: the time the added time counts from, or the zero time where it does not show.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the album.
func albumRow(album *catalog.Album, playing *queue.Item, now time.Time) table.Row {
	return table.Row{
		Cells: []string{
			album.Title, album.Artist, format.Year(album.Year), format.AlbumLength(album.Duration),
			tracksText(album.Tracks), album.Genre, format.AddedAgo(album.Added, now),
		},
		Tag:      "",
		Note:     nil,
		Playing:  playing.IsOfAlbum(album),
		Pending:  false,
		Favorite: false, Failed: false, Selected: false,
	}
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
