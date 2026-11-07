// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Mini player layout, from the design's layout spec.
const (
	// boxMinWidth is the narrowest one-line mini player with a bordered play/pause box.
	boxMinWidth = 44
	// blockMinWidth is the narrowest mini player with the info block beside the controls.
	blockMinWidth = 60
	// queueMinHeight is the lowest window that shows the queue.
	queueMinHeight = 8
	// titleBarMinHeight is the lowest window that shows the title bar.
	titleBarMinHeight = 14
	// lineRows is the height of the one-line player below the queue: the divider, a blank row,
	// the info line, a blank row, the controls and the progress row.
	lineRows = 6
	// boxRows is the height the bordered box adds to the one-line player, one row above the
	// controls and one below.
	boxRows = 2
	// boxMinHeight is the lowest window whose one-line player has the bordered box, which
	// keeps one queue row above the taller player.
	boxMinHeight = queueMinHeight + boxRows
	// blockPlayerRows is the height of the block player below the queue: the divider, the info
	// block, the progress row and a blank row.
	blockPlayerRows = 1 + player.BlockRows + 1 + 1
)

// drawMini draws the bottom-anchored player with the queue above it when there is room. The
// block player shows a playing station's description on the right of its last info row, which
// no next track takes there.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawMini(cv *canvas.Canvas, st *playback.State, vw *view, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	zones := chrome.PlayerZones()

	switch {
	case height < queueMinHeight:
		player.DrawShort(cv, st, zones, pal)
	case width >= blockMinWidth:
		divider := height - blockPlayerRows

		area, tr := player.InsetBlock(width, divider+1, width/layout.Halves)

		player.DrawDivider(cv, divider, pal)

		free := player.DrawBlock(cv, &area, tr, st, vw.marks.Playing(st), vw.artwork.Icons(), zones, pal)

		player.DrawLiveDescription(cv, free[player.BlockRows-1], area.Col+area.Width, divider+player.BlockRows, st, pal)
		drawQueueArea(cv, st, vw, divider, pal)
	default:
		drawLineMini(cv, st, vw, pal)
	}
}

// drawLineMini draws the one-line player below the queue. From 44 columns, when the window is high
// enough for them, it draws the bordered box and the shuffle and repeat icons.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawLineMini(cv *canvas.Canvas, st *playback.State, vw *view, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	// The controls sit just above the progress row on the last row.
	boxed := width >= boxMinWidth && height >= boxMinHeight
	tr := player.Transport{
		Center: width / layout.Halves, Row: height - 1 - 1, Gap: player.ModeGap, Boxed: boxed, Icons: boxed,
	}
	divider := height - lineRows

	// The box's borders take a row above the controls and the row between them and the
	// progress row.
	if tr.Boxed {
		tr.Row--

		divider -= boxRows
	}

	player.DrawDivider(cv, divider, pal)
	player.DrawLine(cv, divider+1+1, tr, st, vw.artwork.Icons(), chrome.PlayerZones(), pal)
	drawQueueArea(cv, st, vw, divider, pal)
}

// drawQueueArea draws the title bar, the up next header and the up next rows above the divider,
// as height allows. The title bar's help hint lines up with the player's right edge.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state whose queue is shown.
//   - vw: the TUI state with the cursor.
//   - divider: the divider row, which the rows stop above.
//   - pal: the styles to draw with.
func drawQueueArea(cv *canvas.Canvas, st *playback.State, vw *view, divider int, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	if height >= titleBarMinHeight {
		end := width - player.Inset(width)

		cv.Text(layout.Margin, 0, appName, pal.AccentBold, -1)
		cv.Text(end-1, 0, "?", pal.MutedBold, 1)
	}

	player.DrawQueueArea(cv, st, vw.cursor, divider, chrome.PlayerZones(), pal)
}

// drawTooSmall draws the message shown below the minimum window size.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pal: the styles to draw with.
func drawTooSmall(cv *canvas.Canvas, pal *style.Palette) {
	// Rows of the message.
	const (
		nameRow = iota
		titleRow
		hintRow
	)

	cv.Text(1, nameRow, appName, pal.AccentBold, -1)
	cv.Text(1, titleRow, "Window too small", pal.Title, -1)
	cv.Text(1, hintRow, fmt.Sprintf("needs at least %d×%d", layout.MinWidth, layout.MinHeight), pal.Muted, -1)
}
