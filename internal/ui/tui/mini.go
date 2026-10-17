// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Layout constants from the design's layout spec.
const (
	// margin is the empty space at the left and right edges, in cells.
	margin = 2
	// labelInset is the column of the divider's label text. Windows wide enough for the label
	// line the player up under it.
	labelInset = margin + 1
	// boxMinWidth is the narrowest one-line mini player with a bordered play/pause box.
	boxMinWidth = 44
	// blockMinWidth is the narrowest mini player with the info block beside the controls.
	blockMinWidth = 60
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
	blockPlayerRows = 1 + blockRows + 1 + 1
	// shortControlsRow is the controls row of the windows too low for the queue, below the
	// top padding, the info line and a blank row.
	shortControlsRow = 3
	// halves divides a width to find its middle column.
	halves = 2
)

// Smallest window gofi can draw.
const (
	// minWidth is the narrowest window gofi can draw.
	minWidth = 30
	// minHeight is the lowest window gofi can draw.
	minHeight = 5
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
func drawMini(cv *canvas.Canvas, st *playback.State, vw *view, pal *palette) {
	width, height := cv.Width(), cv.Height()

	switch {
	case height < queueMinHeight:
		drawShortPlayer(cv, st, pal)
	case width >= blockMinWidth:
		divider := height - blockPlayerRows

		area, tr := insetBlock(width, divider+1, width/halves)

		drawDivider(cv, divider, pal)

		free := drawBlockPlayer(cv, &area, tr, st, &vw.marks, vw.modeIcons(), pal)

		drawLiveDescription(cv, free[blockRows-1], area.col+area.width, divider+blockRows, st, pal)
		drawQueueArea(cv, st, vw, divider, pal)
	default:
		drawLineMini(cv, st, vw, pal)
	}
}

// drawLineMini draws the one-line player below the queue, with the bordered box and the shuffle
// and repeat icons from boxMinWidth columns when the window is high enough for them.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawLineMini(cv *canvas.Canvas, st *playback.State, vw *view, pal *palette) {
	width, height := cv.Width(), cv.Height()

	// The controls sit just above the progress row on the last row.
	boxed := width >= boxMinWidth && height >= boxMinHeight
	tr := transport{center: width / halves, row: height - 1 - 1, gap: modeGap, boxed: boxed, icons: boxed}
	divider := height - lineRows

	// The box's borders take a row above the controls and the row between them and the
	// progress row.
	if tr.boxed {
		tr.row--

		divider -= boxRows
	}

	drawDivider(cv, divider, pal)
	drawLinePlayer(cv, divider+1+1, tr, st, vw.modeIcons(), pal)
	drawQueueArea(cv, st, vw, divider, pal)
}

// drawShortPlayer draws the player of windows too low for the queue: the info line, then the
// controls, then the progress row from six rows, with a blank row between them from seven.
// Five rows show the times beside the controls instead of the progress row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawShortPlayer(cv *canvas.Canvas, st *playback.State, pal *palette) {
	width, height := cv.Width(), cv.Height()
	inset := playerInset(width)

	// Row 0 is padding, and so is the last row.
	const infoRow = 1

	drawInfoLine(cv, inset, infoRow, width-inset-inset, st, pal)

	tr := transport{center: width / halves, row: shortControlsRow, gap: modeGap, boxed: false, icons: false}
	drawTransport(cv, tr, st, nil, pal)

	if height == minHeight {
		drawTimes(cv, tr, inset, width-inset, st, pal)

		return
	}

	drawEndVolume(cv, tr, width-inset, st, pal)
	drawProgress(cv, inset, height-1-1, width-inset-inset, st, pal)
}

// drawLinePlayer draws the one-line player below the divider: the info line, a blank row, the
// controls and the progress row on the last row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the info row.
//   - tr: where the controls go, below the info row.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawLinePlayer(cv *canvas.Canvas, row int, tr transport, st *playback.State, icons *modeIcons, pal *palette) {
	width, height := cv.Width(), cv.Height()
	inset := playerInset(width)

	drawInfoLine(cv, inset, row, width-inset-inset, st, pal)
	drawTransport(cv, tr, st, icons, pal)
	drawEndVolume(cv, tr, width-inset, st, pal)
	drawProgress(cv, inset, height-1, width-inset-inset, st, pal)
}

// playerInset returns the empty cells at each side of the player and the queue.
//
// Parameters:
//   - width: the window width.
//
// Returns:
//   - int: the label inset where the divider is labeled, or the margin.
func playerInset(width int) int {
	if width >= labelMinWidth {
		return labelInset
	}

	return margin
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
