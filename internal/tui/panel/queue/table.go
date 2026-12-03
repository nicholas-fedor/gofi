// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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

// role is where an entry stands in play order against the playing entry.
type role int

// cellStyles are the styles of the cells of one Queue row.
type cellStyles struct {
	// marker styles the playing marker.
	marker canvas.Style
	// index styles the entry number.
	index canvas.Style
	// title styles the title.
	title canvas.Style
	// other styles the artist and the album.
	other canvas.Style
	// length styles the length.
	length canvas.Style
	// favorite styles the favorite's mark and the selection mark.
	favorite canvas.Style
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

// Roles of a Queue entry.
const (
	// rolePlayed is an entry before the playing one.
	rolePlayed role = iota + 1
	// rolePlaying is the playing entry.
	rolePlaying
	// roleUpNext is an entry after the playing one, or any entry while nothing plays.
	roleUpNext
)

// Queue text no board shows, for the counts of tracks and of live streams such as radio
// stations, which have no length.
const (
	// trackNoun follows the count of one track in the Queue panel's title.
	trackNoun = "track"
	// tracksNoun follows any other count of tracks.
	tracksNoun = "tracks"
	// stationNoun follows the count of one live entry in the Queue panel's title.
	stationNoun = "station"
	// stationsNoun follows any other count of live entries.
	stationsNoun = "stations"
)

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
func (c *columns) drawEntry(cv *canvas.Canvas, row, at int, item *queue.Item, length string, styles *cellStyles) {
	num := strconv.Itoa(at + 1)
	albumWidth := max(min(c.albumWidth, c.lengthEnd-canvas.Width(length)-layout.Margin-c.album), 0)

	cv.Text(c.indexEnd-canvas.Width(num), row, num, styles.index, -1)
	cv.Text(c.title, row, canvas.Fit(item.Title, c.titleWidth), styles.title, -1)
	cv.Text(c.artist, row, canvas.Fit(item.Artist, c.artistWidth), styles.other, -1)
	cv.Text(c.album, row, canvas.Fit(item.Album, albumWidth), styles.other, -1)
	cv.Text(c.lengthEnd-canvas.Width(length), row, length, styles.length, -1)
}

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

// roleOf returns where the entry at a position stands against the playing entry.
//
// Parameters:
//   - at: the entry's position in play order.
//   - playing: the playing entry's position, or -1 when nothing plays.
//
// Returns:
//   - role: played before the playing entry, playing at it, and up next after it or when
//     nothing plays.
func roleOf(at, playing int) role {
	switch {
	case at == playing:
		return rolePlaying
	case at < playing:
		return rolePlayed
	default:
		return roleUpNext
	}
}

// rowStyles returns the styles of a row away from the cursor. Played entries are dim
// throughout. The playing entry's title is bold in the playing color. Numbers stay dim and
// lengths muted.
//
// Parameters:
//   - where: where the entry stands against the playing entry.
//   - pal: the styles to draw with.
//
// Returns:
//   - cellStyles: the row's styles.
func rowStyles(where role, pal *style.Palette) cellStyles {
	styles := cellStyles{
		marker:   pal.Style(theme.Playing, theme.Background, false),
		index:    pal.Dim,
		title:    pal.Text,
		other:    pal.Text,
		length:   pal.Muted,
		favorite: pal.Accent,
	}

	switch where {
	case rolePlayed:
		styles.title, styles.other, styles.length = pal.Dim, pal.Dim, pal.Dim
	case rolePlaying:
		styles.title = pal.Style(theme.Playing, theme.Background, true)
	default:
		// Up next entries keep the body text.
	}

	return styles
}

// goneStyles returns the styles of a row away from the cursor whose entry its source found
// cannot play. The row is dim throughout, as a YouTube playlist's detail draws such a video.
// The playing marker and the favorite's mark keep their own colors.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - cellStyles: the row's styles.
func goneStyles(pal *style.Palette) cellStyles {
	return cellStyles{
		marker:   pal.Style(theme.Playing, theme.Background, false),
		index:    pal.Dim,
		title:    pal.Dim,
		other:    pal.Dim,
		length:   pal.Dim,
		favorite: pal.Accent,
	}
}

// pickedStyles returns the styles of a row away from the cursor whose entry the user picked: every
// column and the selection mark in the accent, the title bold while it plays.
//
// Parameters:
//   - playing: whether the entry plays.
//   - pal: the styles to draw with.
//
// Returns:
//   - cellStyles: the row's styles.
func pickedStyles(playing bool, pal *style.Palette) cellStyles {
	return cellStyles{
		marker:   pal.Style(theme.Playing, theme.Background, false),
		index:    pal.Accent,
		title:    pal.Style(theme.Accent, theme.Background, playing),
		other:    pal.Accent,
		length:   pal.Accent,
		favorite: pal.Accent,
	}
}

// cursorStyles returns the styles of the row under the cursor, whatever its role.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - cellStyles: the row's styles, with a bold title.
func cursorStyles(pal *style.Palette) cellStyles {
	return cellStyles{
		marker:   pal.Cursor,
		index:    pal.Cursor,
		title:    pal.CursorBold,
		other:    pal.Cursor,
		length:   pal.Cursor,
		favorite: pal.Cursor,
	}
}

// countText describes the queue for the panel title, such as "18 tracks · 1 h 38 min". Live
// entries have no length. They are counted apart as stations and left out of the total, as in
// "3 tracks · 17 min · 1 station" or "1 station".
//
// Parameters:
//   - entries: the queue.
//
// Returns:
//   - string: the counts and total time, or "" when the queue is empty.
func countText(entries []queue.Entry) string {
	var (
		total        time.Duration
		tracks, live int
	)

	for i := range entries {
		if stations.IsStation(&entries[i].Item) {
			live++

			continue
		}

		tracks++

		total += entries[i].Item.Duration
	}

	var parts []string

	if tracks > 0 {
		parts = append(parts, format.Count(tracks, trackNoun, tracksNoun)+style.Separator+totalText(total))
	}

	if live > 0 {
		parts = append(parts, format.Count(live, stationNoun, stationsNoun))
	}

	return strings.Join(parts, style.Separator)
}

// totalText formats a total time to the nearest minute, such as "1 h 38 min" or "38 min".
//
// Parameters:
//   - total: the total time.
//
// Returns:
//   - string: the formatted time.
func totalText(total time.Duration) string {
	minutes := int(total.Round(time.Minute) / time.Minute)
	hours := minutes / int(time.Hour/time.Minute)

	if hours == 0 {
		return fmt.Sprintf("%d min", minutes)
	}

	return fmt.Sprintf("%d h %d min", hours, minutes%int(time.Hour/time.Minute))
}

// footerText describes the queue around the playing entry, such as "played 5 · up next 12".
//
// Parameters:
//   - count: how many entries the queue holds.
//   - playing: the playing entry's position, or -1 when nothing plays.
//
// Returns:
//   - string: the played and up next counts, or "" when the queue is empty.
func footerText(count, playing int) string {
	if count == 0 {
		return ""
	}

	played := max(playing, 0)
	upNext := count - played

	if playing >= 0 {
		upNext--
	}

	return "played " + format.Thousands(played) + style.Separator + "up next " + format.Thousands(upNext)
}

// lengthText formats an entry's length for the Queue view. A live entry shows live. Any other
// entry shows its length, or nothing when the length is unknown.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - string: caption.LiveLength, "", or the length, such as "6:05".
func lengthText(item *queue.Item) string {
	switch {
	case stations.IsStation(item):
		return caption.LiveLength
	case item.Duration <= 0:
		return ""
	default:
		return format.Clock(item.Duration)
	}
}
