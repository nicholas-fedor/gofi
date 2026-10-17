// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Up next list geometry and divider labels.
const (
	// queueIndexEnd is the column just right of the queue row numbers.
	queueIndexEnd = 4
	// queueTitleCol is the first column of the queue titles.
	queueTitleCol = 5
	// artistOffset places the artist column this far right of the middle, which matches the
	// 120-column design board.
	artistOffset = 4
	// NowPlayingLabel names the player at the left of the divider.
	NowPlayingLabel = " Now playing "
	// nextLabel names the next track at the right of the divider.
	nextLabel = " Next "
	// UpNextHeader heads the up next list of the mini player and of the Now playing view.
	UpNextHeader = "UP NEXT"
	// LiveLength takes the place of a live entry's length in the lists that show lengths.
	LiveLength = "live"
	// artistMinWidth is the narrowest window whose queue shows an artist column.
	artistMinWidth = 120
	// headerMinHeight is the lowest window that shows the up next header.
	headerMinHeight = 12
)

// DrawQueueArea draws the up next header and the up next rows above the divider, below the
// title bar's row, as height allows. Their right edge lines up with the player's.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state whose queue is shown.
//   - cursor: the index of the highlighted entry.
//   - divider: the divider row, which the rows stop above.
//   - zones: the zones the rows take clicks with.
//   - pal: the styles to draw with.
func DrawQueueArea(cv *canvas.Canvas, st *playback.State, cursor, divider int, zones *Zones, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	end := width - Inset(width)
	top := 1

	next := st.UpNext()

	if height >= headerMinHeight {
		cv.Text(layout.Margin, top, UpNextHeader, pal.DimBold, -1)

		summary := QueueSummary(next)
		cv.Text(end-canvas.Width(summary), top, summary, pal.Dim, -1)

		top++
	}

	area := layout.Rect{Col: 0, Row: top, Width: end, Height: divider - top}

	drawQueueRows(cv, &area, next, cursor, zones, pal)
}

// drawQueueRows draws up next entries from the top of area down, highlighting the cursor row
// across the whole window. A click on a row moves the cursor to it, and a double-click plays it.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - area: the rows to draw on, whose width ends just right of the lengths.
//   - entries: the up next entries.
//   - cursor: the index of the highlighted entry.
//   - zones: the zones the rows take clicks with.
//   - pal: the styles to draw with.
func drawQueueRows(
	cv *canvas.Canvas, area *layout.Rect, entries []playback.Entry, cursor int, zones *Zones, pal *style.Palette,
) {
	// Wide windows add an artist column between the title and the length.
	width, end := cv.Width(), area.Col+area.Width
	artist := width >= artistMinWidth

	for i := 0; i < area.Height && i < len(entries); i++ {
		item := entries[i].Item
		row := area.Row + i

		index, title, other := pal.Dim, pal.Text, pal.Dim
		if i == cursor {
			cv.Fill(0, row, width, 1, pal.Cursor)

			index, title, other = pal.Cursor, pal.CursorBold, pal.Cursor
		}

		num := strconv.Itoa(i + 1)
		cv.Text(queueIndexEnd-canvas.Width(num), row, num, index, -1)

		length := EntryLength(&item)
		titleEnd := end - canvas.Width(length) - layout.Margin

		if artist {
			artistCol := width/layout.Halves + artistOffset

			titleEnd = artistCol - layout.Margin

			room := end - artistCol - layout.Margin - canvas.Width(length)
			cv.Text(artistCol, row, canvas.Fit(item.Artist, room), other, -1)
		}

		cv.Text(queueTitleCol, row, canvas.Fit(item.Title, titleEnd-queueTitleCol), title, -1)
		cv.Text(end-canvas.Width(length), row, length, other, -1)
		cv.Mark(0, row, width, 1, zones.UpNextRow(i))
	}
}

// DrawDivider draws the rule above the player, labeled "Now playing" when the window is wide.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the rule.
//   - pal: the styles to draw with.
func DrawDivider(cv *canvas.Canvas, row int, pal *style.Palette) {
	width := cv.Width()

	style.DrawRule(cv, 0, row, width, pal.Border)

	if width >= labelMinWidth {
		cv.Text(layout.Margin, row, NowPlayingLabel, pal.MutedBold, -1)
	}
}

// DrawNextLabel labels the divider "Next" at the right, mirroring "Now playing" at the left. The
// label opens the Queue view, as the next track below it does.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the divider.
//   - zones: the zones the label takes clicks with.
//   - pal: the styles to draw with.
func DrawNextLabel(cv *canvas.Canvas, row int, zones *Zones, pal *style.Palette) {
	col := cv.Width() - layout.Margin - canvas.Width(nextLabel)

	cv.Text(col, row, nextLabel, pal.MutedBold, -1)
	cv.Mark(col, row, canvas.Width(nextLabel), 1, zones.QueueView)
}

// QueueSummary describes entries as "12 · 65 min". Live entries, which have no length, count
// among the entries and are left out of the minutes, and entries that are all live read as
// "1 · live".
//
// Parameters:
//   - entries: the entries to describe.
//
// Returns:
//   - string: the entry count and total length in minutes.
func QueueSummary(entries []playback.Entry) string {
	var total time.Duration

	timed := 0

	for i := range entries {
		if !IsLive(&entries[i].Item) {
			timed++

			total += entries[i].Item.Duration
		}
	}

	if timed == 0 && len(entries) > 0 {
		return strconv.Itoa(len(entries)) + style.Separator + LiveLength
	}

	return fmt.Sprintf(
		"%d%s%d min",
		len(entries),
		style.Separator,
		int(total.Round(time.Minute)/time.Minute),
	)
}

// EntryLength formats an entry's length for the up next lists: live for a live entry, and the
// length otherwise, 0:00 when it is unknown.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - string: LiveLength, or the length, such as "6:05".
func EntryLength(item *playback.Item) string {
	if IsLive(item) {
		return LiveLength
	}

	return format.Clock(item.Duration)
}

// IsLive reports whether an entry is a live stream, such as a radio station, which has no length.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - bool: whether the item comes from internet radio.
func IsLive(item *playback.Item) bool {
	return item.Source == sources.RadioKey
}
