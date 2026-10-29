// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// columns are the columns of the Queue list inside a panel.
type columns struct {
	// marker is the cell of the playing marker.
	marker int
	// indexEnd is the column just right of the entry numbers.
	indexEnd int
	// title is the first column of the titles.
	title int
	// titleWidth is the width of the titles.
	titleWidth int
	// artist is the first column of the artists.
	artist int
	// artistWidth is the width of the artists.
	artistWidth int
	// album is the first column of the albums.
	album int
	// albumWidth is the width of the albums.
	albumWidth int
	// lengthEnd is the column just right of the lengths.
	lengthEnd int
}

// Queue list layout, from the design board.
const (
	// indexDigits is the fewest cells the entry numbers take, so short queues line up with the
	// board.
	indexDigits = 3
	// markerCells is the cell left of the entry numbers that holds the playing marker.
	markerCells = 1
	// titleShare is the numerator of the title's share, which gives the title two fifths of the
	// room between the title column and the length. The artist and the album split the rest.
	titleShare = 2
	// titleParts is the denominator of the title's share.
	titleParts = 5
)

// columnsOf returns the columns of the Queue list inside a panel. The playing marker takes the
// first cell, and the entry numbers end three cells later, or further for a queue of a thousand
// entries or more. The title follows after a gap, and the length ends one cell before the
// border, as the rule below the header does. The title takes two fifths of the room between
// them. The artist and the album split the rest. That lands every column where the 120-column
// board has it.
//
// Parameters:
//   - inside: the inside of the panel.
//   - count: how many entries the queue holds.
//
// Returns:
//   - columns: the columns.
func columnsOf(inside *layout.Rect, count int) columns {
	indexEnd := inside.Col + markerCells + max(len(strconv.Itoa(count)), indexDigits)
	title := indexEnd + layout.Margin
	lengthEnd := inside.Col + inside.Width - 1

	room := max(lengthEnd-table.LengthWidth-title, 0)
	titleRoom := room * titleShare / titleParts
	artistRoom := (room - titleRoom) / layout.Halves
	albumRoom := room - titleRoom - artistRoom

	return columns{
		marker:      inside.Col,
		indexEnd:    indexEnd,
		title:       title,
		titleWidth:  max(titleRoom-layout.Margin, 0),
		artist:      title + titleRoom,
		artistWidth: max(artistRoom-layout.Margin, 0),
		album:       title + titleRoom + artistRoom,
		albumWidth:  max(albumRoom-layout.Margin, 0),
		lengthEnd:   lengthEnd,
	}
}

// drawEntry draws the number, title, artist, album and length of one entry in the columns. A
// length wider than the column, such as unavailable, cuts the album short of it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - at: the entry's position in play order, from zero.
//   - item: the entry's item.
//   - length: what the length column reads, such as 6:05.
//   - styles: the styles of the row.
func (c *columns) drawEntry(cv *canvas.Canvas, row, at int, item *playback.Item, length string, styles *cellStyles) {
	num := strconv.Itoa(at + 1)
	albumWidth := max(min(c.albumWidth, c.lengthEnd-canvas.Width(length)-layout.Margin-c.album), 0)

	cv.Text(c.indexEnd-canvas.Width(num), row, num, styles.index, -1)
	cv.Text(c.title, row, canvas.Fit(item.Title, c.titleWidth), styles.title, -1)
	cv.Text(c.artist, row, canvas.Fit(item.Artist, c.artistWidth), styles.other, -1)
	cv.Text(c.album, row, canvas.Fit(item.Album, albumWidth), styles.other, -1)
	cv.Text(c.lengthEnd-canvas.Width(length), row, length, styles.length, -1)
}
