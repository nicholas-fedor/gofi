// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Layout constants from the design's layout spec.
const (
	// margin is the empty space at the left and right edges, in cells.
	margin = 2
	// artCols and artRows are the size of the cover art.
	artCols = 8
	artRows = 4
	// artMinWidth is the narrowest window that shows cover art.
	artMinWidth = 60
	// labelMinWidth is the narrowest window whose divider is labeled "Now playing".
	labelMinWidth = 80
	// artistMinWidth is the narrowest window whose queue shows an artist column.
	artistMinWidth = 120
	// Window heights at which the mini layout adds each element.
	queueMinHeight    = 8
	headerMinHeight   = 12
	titleBarMinHeight = 14
	// playerRows is the height of the player with the queue above it, including the divider
	// and the bottom padding.
	playerRows = 6
	// infoRows is the title and album rows above the progress bar.
	infoRows = 2
	// Columns of the queue rows.
	queueIndexEnd = 4
	queueTitleCol = 5
	// artistOffset places the artist column this far right of the middle, which matches the
	// 120-column design board.
	artistOffset = 4
)

// minWidth and minHeight are the smallest window gofi can draw.
const (
	minWidth  = 30
	minHeight = 5
)

// view is the TUI state that is not playback state.
type view struct {
	// cursor is the highlighted row of the up next list.
	cursor int
}

// drawMini draws the bottom-anchored player with the queue above it when there is room.
func drawMini(c *canvas.Canvas, st *playback.State, v *view, p *palette) {
	width, height := c.Width(), c.Height()

	x := margin
	if width >= artMinWidth && height > minHeight {
		x = margin + artCols + margin
	}

	avail := width - margin - x

	// Row 0 is padding. A blank row separates the info from the controls or the progress bar.
	const top = 1

	switch height {
	case minHeight:
		drawTitleRow(c, x, top, avail, st, p)
		drawControlsRow(c, x, top+2, avail, st, rightTime, p)

		return
	case minHeight + 1:
		drawPlayer(c, x, top, avail, st, p)
	case minHeight + 2:
		drawTitleRow(c, x, top, avail, st, p)
		drawAlbumRow(c, x, top+1, avail, st, p)
		drawProgressRow(c, x, top+infoRows+1, avail, st, p)
		drawControlsRow(c, x, top+infoRows+2, avail, st, rightVolume, p)
	default:
		drawDivider(c, height-playerRows, p)
		drawPlayer(c, x, height-playerRows+1, avail, st, p)
		drawQueueArea(c, st, v, p)
	}

	if x != margin {
		artTop := top
		if height >= queueMinHeight {
			artTop = height - playerRows + 1
		}

		drawArt(c, margin, artTop, p)
	}
}

// drawPlayer draws the four player rows: title, album, progress and controls.
func drawPlayer(c *canvas.Canvas, x, y, w int, st *playback.State, p *palette) {
	drawTitleRow(c, x, y, w, st, p)
	drawAlbumRow(c, x, y+1, w, st, p)
	drawProgressRow(c, x, y+infoRows, w, st, p)
	drawControlsRow(c, x, y+infoRows+1, w, st, rightVolume, p)
}

// drawQueueArea draws the title bar, the up next header and the up next rows above the
// divider, as height allows.
func drawQueueArea(c *canvas.Canvas, st *playback.State, v *view, p *palette) {
	width, height := c.Width(), c.Height()
	top := 1

	if height >= titleBarMinHeight {
		c.Text(margin, 0, appName, p.accentBold, -1)
		c.Text(width-margin-1, 0, "?", p.mutedBold, 1)
	}

	next := upNext(st)

	if height >= headerMinHeight {
		c.Text(margin, top, "UP NEXT", p.dimBold, -1)

		summary := queueSummary(next)
		c.Text(width-margin-canvas.Width(summary), top, summary, p.dim, -1)

		top++
	}

	drawQueueRows(c, top, height-playerRows-top, next, v.cursor, p)
}

// drawQueueRows draws up to rows entries from y down, highlighting the cursor row.
func drawQueueRows(
	c *canvas.Canvas,
	y, rows int,
	entries []playback.Entry,
	cursor int,
	p *palette,
) {
	width := c.Width()
	artist := width >= artistMinWidth

	for i := 0; i < rows && i < len(entries); i++ {
		item := entries[i].Item
		row := y + i

		index, title, other := p.dim, p.text, p.dim
		if i == cursor {
			c.Fill(0, row, width, 1, p.cursor)
			index, title, other = p.cursor, p.cursorBold, p.cursor
		}

		num := strconv.Itoa(i + 1)
		c.Text(queueIndexEnd-canvas.Width(num), row, num, index, -1)

		length := clock(item.Duration)
		end := width - margin
		titleEnd := end - canvas.Width(length) - margin

		if artist {
			artistCol := width/2 + artistOffset
			titleEnd = artistCol - margin
			c.Text(
				artistCol,
				row,
				canvas.Fit(item.Artist, end-artistCol-margin-canvas.Width(length)),
				other,
				-1,
			)
		}

		c.Text(queueTitleCol, row, canvas.Fit(item.Title, titleEnd-queueTitleCol), title, -1)
		c.Text(end-canvas.Width(length), row, length, other, -1)
	}
}

// drawDivider draws the rule between the queue and the player, labeled when the window is wide.
func drawDivider(c *canvas.Canvas, y int, p *palette) {
	width := c.Width()

	for x := range width {
		c.Text(x, y, glyphRule, p.border, 1)
	}

	if width >= labelMinWidth {
		c.Text(margin, y, " Now playing ", p.mutedBold, -1)
	}
}

// drawTooSmall draws the message shown below the minimum window size.
func drawTooSmall(c *canvas.Canvas, p *palette) {
	c.Text(1, 0, appName, p.accentBold, -1)
	c.Text(1, 1, "Window too small", p.title, -1)
	c.Text(1, 2, fmt.Sprintf("needs at least %d×%d", minWidth, minHeight), p.muted, -1)
}

// upNext returns the entries after the current one, or the whole queue when nothing is current.
func upNext(st *playback.State) []playback.Entry {
	idx := st.Index()
	if idx < 0 {
		return st.Queue
	}

	return st.Queue[idx+1:]
}

// queueSummary describes entries as "12 · 58 min".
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
