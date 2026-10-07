// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// view is the TUI state that is not playback state.
type view struct {
	// cursor is the highlighted row of the up next list.
	cursor int
}

// Layout constants from the design's layout spec.
const (
	// margin is the empty space at the left and right edges, in cells.
	margin = 2
	// artCols is the width of the cover art.
	artCols = 8
	// artRows is the height of the cover art.
	artRows = 4
	// artMinWidth is the narrowest window that shows cover art.
	artMinWidth = 60
	// labelMinWidth is the narrowest window whose divider is labeled "Now playing".
	labelMinWidth = 80
	// artistMinWidth is the narrowest window whose queue shows an artist column.
	artistMinWidth = 120
	// queueMinHeight is the lowest window that shows the queue.
	queueMinHeight = 8
	// headerMinHeight is the lowest window that shows the up next header.
	headerMinHeight = 12
	// titleBarMinHeight is the lowest window that shows the title bar.
	titleBarMinHeight = 14
	// spacedHeight is the window height whose player adds the album and progress rows to the
	// smallest layout, keeping its blank row.
	spacedHeight = minHeight + 2
	// playerRows is the height of the player with the queue above it, including the divider
	// and the bottom padding.
	playerRows = 6
	// infoRows is the title and album rows above the progress bar.
	infoRows = 2
	// blankRows is the gap between the info and the controls or progress bar in the layouts
	// without a queue.
	blankRows = 1
	// queueIndexEnd is the column just right of the queue row numbers.
	queueIndexEnd = 4
	// queueTitleCol is the first column of the queue titles.
	queueTitleCol = 5
	// artistOffset places the artist column this far right of the middle, which matches the
	// 120-column design board.
	artistOffset = 4
	// halves divides the window width to find its middle column.
	halves = 2
)

// Smallest window gofi can draw.
const (
	// minWidth is the narrowest window gofi can draw.
	minWidth = 30
	// minHeight is the lowest window gofi can draw.
	minHeight = 5
)

// drawMini draws the bottom-anchored player with the queue above it when there is room.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawMini(cv *canvas.Canvas, st *playback.State, vw *view, pal *palette) {
	width, height := cv.Width(), cv.Height()

	col := margin
	if width >= artMinWidth && height > minHeight {
		col = margin + artCols + margin
	}

	avail := width - margin - col

	// Row 0 is padding. A blank row separates the info from the controls or the progress bar.
	const top = 1

	switch height {
	case minHeight:
		drawTitleRow(cv, col, top, avail, st, pal)
		drawControlsRow(cv, col, top+1+blankRows, avail, st, rightTime, pal)

		return
	case minHeight + 1:
		drawPlayer(cv, col, top, avail, st, pal)
	case spacedHeight:
		drawTitleRow(cv, col, top, avail, st, pal)
		drawAlbumRow(cv, col, top+1, avail, st, pal)
		drawProgressRow(cv, col, top+infoRows+blankRows, avail, st, pal)
		drawControlsRow(cv, col, top+infoRows+blankRows+1, avail, st, rightVolume, pal)
	default:
		drawDivider(cv, height-playerRows, pal)
		drawPlayer(cv, col, height-playerRows+1, avail, st, pal)
		drawQueueArea(cv, st, vw, pal)
	}

	if col != margin {
		artTop := top
		if height >= queueMinHeight {
			artTop = height - playerRows + 1
		}

		drawArt(cv, margin, artTop, pal)
	}
}

// drawPlayer draws the four player rows: title, album, progress and controls.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the player.
//   - row: the title row.
//   - width: the width of the player in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawPlayer(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *palette) {
	drawTitleRow(cv, col, row, width, st, pal)
	drawAlbumRow(cv, col, row+1, width, st, pal)
	drawProgressRow(cv, col, row+infoRows, width, st, pal)
	drawControlsRow(cv, col, row+infoRows+1, width, st, rightVolume, pal)
}

// drawQueueArea draws the title bar, the up next header and the up next rows above the
// divider, as height allows.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state whose queue is shown.
//   - vw: the TUI state with the cursor.
//   - pal: the styles to draw with.
func drawQueueArea(cv *canvas.Canvas, st *playback.State, vw *view, pal *palette) {
	width, height := cv.Width(), cv.Height()
	top := 1

	if height >= titleBarMinHeight {
		cv.Text(margin, 0, appName, pal.accentBold, -1)
		cv.Text(width-margin-1, 0, "?", pal.mutedBold, 1)
	}

	next := upNext(st)

	if height >= headerMinHeight {
		cv.Text(margin, top, "UP NEXT", pal.dimBold, -1)

		summary := queueSummary(next)
		cv.Text(width-margin-canvas.Width(summary), top, summary, pal.dim, -1)

		top++
	}

	drawQueueRows(cv, top, height-playerRows-top, next, vw.cursor, pal)
}

// drawQueueRows draws up to rows entries from top down, highlighting the cursor row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - top: the row of the first entry.
//   - rows: the most entries to draw.
//   - entries: the up next entries.
//   - cursor: the index of the highlighted entry.
//   - pal: the styles to draw with.
func drawQueueRows(
	cv *canvas.Canvas,
	top, rows int,
	entries []playback.Entry,
	cursor int,
	pal *palette,
) {
	// Wide windows add an artist column between the title and the length.
	width := cv.Width()
	artist := width >= artistMinWidth

	for i := 0; i < rows && i < len(entries); i++ {
		item := entries[i].Item
		row := top + i

		index, title, other := pal.dim, pal.text, pal.dim
		if i == cursor {
			cv.Fill(0, row, width, 1, pal.cursor)

			index, title, other = pal.cursor, pal.cursorBold, pal.cursor
		}

		num := strconv.Itoa(i + 1)
		cv.Text(queueIndexEnd-canvas.Width(num), row, num, index, -1)

		length := clock(item.Duration)
		end := width - margin
		titleEnd := end - canvas.Width(length) - margin

		if artist {
			artistCol := width/halves + artistOffset

			titleEnd = artistCol - margin
			cv.Text(
				artistCol,
				row,
				canvas.Fit(item.Artist, end-artistCol-margin-canvas.Width(length)),
				other,
				-1,
			)
		}

		cv.Text(queueTitleCol, row, canvas.Fit(item.Title, titleEnd-queueTitleCol), title, -1)
		cv.Text(end-canvas.Width(length), row, length, other, -1)
	}
}

// drawDivider draws the rule between the queue and the player, labeled when the window is wide.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the rule.
//   - pal: the styles to draw with.
func drawDivider(cv *canvas.Canvas, row int, pal *palette) {
	width := cv.Width()

	for x := range width {
		cv.Text(x, row, glyphRule, pal.border, 1)
	}

	if width >= labelMinWidth {
		cv.Text(margin, row, " Now playing ", pal.mutedBold, -1)
	}
}

// drawTooSmall draws the message shown below the minimum window size.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pal: the styles to draw with.
func drawTooSmall(cv *canvas.Canvas, pal *palette) {
	// Rows of the message.
	const (
		nameRow = iota
		titleRow
		hintRow
	)

	cv.Text(1, nameRow, appName, pal.accentBold, -1)
	cv.Text(1, titleRow, "Window too small", pal.title, -1)
	cv.Text(1, hintRow, fmt.Sprintf("needs at least %d×%d", minWidth, minHeight), pal.muted, -1)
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

// queueSummary describes entries as "12 · 58 min".
//
// Parameters:
//   - entries: the entries to describe.
//
// Returns:
//   - string: the entry count and total length in minutes.
func queueSummary(entries []playback.Entry) string {
	var total time.Duration

	for _, e := range entries {
		total += e.Item.Duration
	}

	return fmt.Sprintf(
		"%d%s%d min",
		len(entries),
		separator,
		int(total.Round(time.Minute)/time.Minute),
	)
}
