// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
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
	// nowPlayingLabel names the player at the left of the divider.
	nowPlayingLabel = " Now playing "
	// nextLabel names the next track at the right of the divider.
	nextLabel = " Next "
	// upNextHeader heads the up next list of the mini player and of the Now playing view.
	upNextHeader = "UP NEXT"
)

// drawQueueArea draws the title bar, the up next header and the up next rows above the
// divider, as height allows. Their right edge lines up with the player's.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state whose queue is shown.
//   - vw: the TUI state with the cursor.
//   - divider: the divider row, which the rows stop above.
//   - pal: the styles to draw with.
func drawQueueArea(cv *canvas.Canvas, st *playback.State, vw *view, divider int, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	end := width - playerInset(width)
	top := 1

	if height >= titleBarMinHeight {
		cv.Text(layout.Margin, 0, appName, pal.AccentBold, -1)
		cv.Text(end-1, 0, "?", pal.MutedBold, 1)
	}

	next := upNext(st)

	if height >= headerMinHeight {
		cv.Text(layout.Margin, top, upNextHeader, pal.DimBold, -1)

		summary := queueSummary(next)
		cv.Text(end-canvas.Width(summary), top, summary, pal.Dim, -1)

		top++
	}

	drawQueueRows(cv, &layout.Rect{Col: 0, Row: top, Width: end, Height: divider - top}, next, vw.cursor, pal)
}

// drawQueueRows draws up next entries from the top of area down, highlighting the cursor row
// across the whole window. A click on a row moves the cursor to it, and a double-click plays it.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - area: the rows to draw on, whose width ends just right of the lengths.
//   - entries: the up next entries.
//   - cursor: the index of the highlighted entry.
//   - pal: the styles to draw with.
func drawQueueRows(cv *canvas.Canvas, area *layout.Rect, entries []playback.Entry, cursor int, pal *style.Palette) {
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

		length := entryLength(&item)
		titleEnd := end - canvas.Width(length) - layout.Margin

		if artist {
			artistCol := width/layout.Halves + artistOffset

			titleEnd = artistCol - layout.Margin

			room := end - artistCol - layout.Margin - canvas.Width(length)
			cv.Text(artistCol, row, canvas.Fit(item.Artist, room), other, -1)
		}

		cv.Text(queueTitleCol, row, canvas.Fit(item.Title, titleEnd-queueTitleCol), title, -1)
		cv.Text(end-canvas.Width(length), row, length, other, -1)
		cv.Mark(0, row, width, 1, upNextRowZone{index: i})
	}
}

// drawDivider draws the rule above the player, labeled "Now playing" when the window is wide.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the rule.
//   - pal: the styles to draw with.
func drawDivider(cv *canvas.Canvas, row int, pal *style.Palette) {
	width := cv.Width()

	style.DrawRule(cv, 0, row, width, pal.Border)

	if width >= labelMinWidth {
		cv.Text(layout.Margin, row, nowPlayingLabel, pal.MutedBold, -1)
	}
}

// drawNextLabel labels the divider "Next" at the right, mirroring "Now playing" at the left. The
// label opens the Queue view, as the next track below it does.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the divider.
//   - pal: the styles to draw with.
func drawNextLabel(cv *canvas.Canvas, row int, pal *style.Palette) {
	col := cv.Width() - layout.Margin - canvas.Width(nextLabel)

	cv.Text(col, row, nextLabel, pal.MutedBold, -1)
	cv.Mark(col, row, canvas.Width(nextLabel), 1, queueViewZone{})
}

// upNext returns the entries after the current one, or the whole queue when nothing is current.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - []playback.Entry: the up next entries, sharing the queue's backing array.
func upNext(st *playback.State) []playback.Entry {
	idx := st.Index()
	if idx < 0 {
		return st.Queue
	}

	return st.Queue[idx+1:]
}

// queueSummary describes entries as "12 · 65 min". Live entries, which have no length, count
// among the entries and are left out of the minutes, and entries that are all live read as
// "1 · live".
//
// Parameters:
//   - entries: the entries to describe.
//
// Returns:
//   - string: the entry count and total length in minutes.
func queueSummary(entries []playback.Entry) string {
	var total time.Duration

	timed := 0

	for i := range entries {
		if !isLive(&entries[i].Item) {
			timed++

			total += entries[i].Item.Duration
		}
	}

	if timed == 0 && len(entries) > 0 {
		return strconv.Itoa(len(entries)) + style.Separator + liveLength
	}

	return fmt.Sprintf(
		"%d%s%d min",
		len(entries),
		style.Separator,
		int(total.Round(time.Minute)/time.Minute),
	)
}
