// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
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
	blockPlayerRows = 1 + layout.BlockRows + 1 + 1
)

// drawMini draws the bottom-anchored player with the queue above it when there is room. The
// block player shows a playing station's description on the right of its last info row, which
// no next track takes there.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: what the player shows.
//   - pal: the styles to draw with.
func drawMini(cv *canvas.Canvas, playing *Playing, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	st := playing.State

	switch {
	case height < queueMinHeight:
		player.DrawShort(cv, st, pal)
	case width >= blockMinWidth:
		divider := height - blockPlayerRows

		area, tr := player.InsetBlock(width, divider+1, width/layout.Halves)

		player.DrawDivider(cv, divider, pal)

		free := player.DrawBlock(cv, &area, tr, st, playing.Mark, playing.Icons, pal)

		player.DrawLiveDescription(cv, free[layout.BlockRows-1], area.Col+area.Width, divider+layout.BlockRows, st, pal)
		drawQueueArea(cv, playing, divider, pal)
	default:
		drawLineMini(cv, playing, pal)
	}
}

// drawLineMini draws the one-line player below the queue. From 44 columns, when the window is high
// enough for them, it draws the bordered box and the shuffle and repeat icons.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: what the player shows.
//   - pal: the styles to draw with.
func drawLineMini(cv *canvas.Canvas, playing *Playing, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	// The controls sit just above the progress row on the last row.
	boxed := width >= boxMinWidth && height >= boxMinHeight
	tr := transport.Transport{
		Center: width / layout.Halves, Row: height - 1 - 1, Gap: transport.ModeGap, Boxed: boxed, Icons: boxed,
	}
	divider := height - lineRows

	// The box's borders take a row above the controls and the row between them and the
	// progress row.
	if tr.Boxed {
		tr.Row--

		divider -= boxRows
	}

	player.DrawDivider(cv, divider, pal)
	player.DrawLine(cv, divider+1+1, tr, playing.State, playing.Icons, pal)
	drawQueueArea(cv, playing, divider, pal)
}

// drawQueueArea draws the title bar, the up next header and the up next rows above the divider,
// as height allows. The title bar's help hint lines up with the player's right edge.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: the playback state whose queue is shown, and the up next cursor.
//   - divider: the divider row, which the rows stop above.
//   - pal: the styles to draw with.
func drawQueueArea(cv *canvas.Canvas, playing *Playing, divider int, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	if height >= titleBarMinHeight {
		end := width - layout.PlayerInset(width)

		cv.Text(layout.Margin, 0, build.Name, pal.AccentBold, -1)
		cv.Text(end-1, 0, "?", pal.MutedBold, 1)
	}

	upnext.DrawMiniQueue(cv, playing.State, playing.Cursor, divider, pal)
}
