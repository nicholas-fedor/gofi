// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mini

import (
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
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
	// lineRows is the height of the one-line player below the queue. Its rows are the divider, a
	// blank row, the info line, a blank row, the controls, and the progress row.
	lineRows = 6
	// boxRows is the height the bordered box adds to the one-line player, one above the controls
	// and one below.
	boxRows = 2
	// boxMinHeight is the lowest window whose one-line player has the bordered box, which keeps one
	// queue row above the taller player.
	boxMinHeight = queueMinHeight + boxRows
	// blockPlayerRows is the height of the block player below the queue. Its rows are the divider,
	// the info block, the progress row, and a blank row.
	blockPlayerRows = 1 + layout.BlockRows + 1 + 1
)

// Draw draws the bottom-anchored player, and the title bar on the top row when there is room.
//
// The block player shows a playing station's description on the right of its last info row, which
// no next track takes there. The queue shows above the divider when the window has room for it, and
// the caller draws it there.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: what the player shows.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the divider row the queue stops above.
//   - bool: true when the window has room for the queue above the divider.
func Draw(cv *canvas.Canvas, playing *player.Playing, pal *style.Palette) (int, bool) {
	width, height := cv.Width(), cv.Height()
	st := playing.State

	var divider int

	switch {
	case height < queueMinHeight:
		player.DrawShort(cv, playing, pal)

		return 0, false
	case width >= blockMinWidth:
		divider = height - blockPlayerRows

		area, tr := player.InsetBlock(width, divider+1, width/layout.Halves)

		player.DrawDivider(cv, divider, pal)

		free := player.DrawBlock(cv, &area, tr, playing, pal)

		player.DrawLiveDescription(cv, free[layout.BlockRows-1], area.Col+area.Width, divider+layout.BlockRows, st, pal)
	default:
		divider = drawLineMini(cv, playing, pal)
	}

	drawTitleBar(cv, pal)

	return divider, true
}

// drawLineMini draws the one-line player below the queue.
//
// From 44 columns, when the window is high enough for it, it draws the bordered box.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: what the player shows.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the divider row the queue stops above.
func drawLineMini(cv *canvas.Canvas, playing *player.Playing, pal *style.Palette) int {
	width, height := cv.Width(), cv.Height()

	// The controls are on the row above the progress row, which is the last row.
	boxed := width >= boxMinWidth && height >= boxMinHeight
	tr := transport.Transport{
		Center: width / layout.Halves, Row: height - 1 - 1, Gap: transport.ModeGap,
		Edge: width - layout.PlayerInset(width), Follows: transport.FollowsVolume, Boxed: boxed,
	}
	divider := height - lineRows

	// The box's borders take a row above the controls and the row between them and the
	// progress row.
	if tr.Boxed {
		tr.Row--

		divider -= boxRows
	}

	player.DrawDivider(cv, divider, pal)
	player.DrawLine(cv, divider+1+1, tr, playing, pal)

	return divider
}

// drawTitleBar draws the title bar on the top row from 14 rows, which the lower windows leave out.
//
// The title bar's help hint ends at the player's right edge.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - pal: the styles to draw with.
func drawTitleBar(cv *canvas.Canvas, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	if height < titleBarMinHeight {
		return
	}

	end := width - layout.PlayerInset(width)

	cv.Text(layout.Margin, 0, build.Name, pal.AccentBold, -1)
	cv.Text(end-1, 0, "?", pal.MutedBold, 1)
}
