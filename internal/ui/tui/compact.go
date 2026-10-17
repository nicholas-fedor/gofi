// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Compact layout geometry, from the 80x24 design board.
const (
	// compactTop is the first row of the main panel, below the header and the tab strip.
	compactTop = 2
	// compactPlayerRows is the player area: the divider, the info block and the progress row.
	compactPlayerRows = 1 + blockRows + 1
	// compactShift moves the controls this far left of the center column, so the controls and
	// the volume after them balance against the Next block.
	compactShift = 3
)

// drawCompact draws the compact layout: the header, the tab strip, the open tab's panel or the
// view in its place, and the player. While the Search, Now playing or Settings view shows in the
// open tab's place, no tab is highlighted.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawCompact(cv *canvas.Canvas, st *playback.State, vw *view, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	box := boxOf(vw)
	place := compactBoxPlace(width)

	active := vw.tab
	if tabHidden(vw) {
		active = 0
	}

	drawHeader(cv, crumbsOf(vw), &box, &place, pal)
	drawTabs(cv, 1, active, pal)

	area := mainPanelRect(width, height)
	drawMainPanel(cv, &area, st, vw, pal)
	drawCompactPlayer(cv, height-compactPlayerRows, st, &vw.marks, vw.modeIcons(), pal)
}

// drawCompactPlayer draws the divider and the player rows from row down, with the next track
// mirrored on the right. A radio station with no entry after it shows its description on the
// right of the last info row, above the stream's format on the live row. The info block opens the
// Now playing view, and the next track opens the Queue view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the divider row.
//   - st: the playback state to show.
//   - marks: whether the current item is a favorite.
//   - pal: the styles to draw with.
func drawCompactPlayer(
	cv *canvas.Canvas, row int, st *playback.State, marks *favoriteMarks, icons *modeIcons, pal *style.Palette,
) {
	width := cv.Width()
	surface := style.On(pal.Theme, theme.Surface)

	cv.Fill(0, row, width, compactPlayerRows, surface.Base)
	drawDivider(cv, row, &surface)

	area, tr := insetBlock(width, row+1, width/layout.Halves-compactShift)
	free := drawBlockPlayer(cv, &area, tr, st, marks, icons, &surface)

	markInfoBlock(cv, area.Col, area.Row, tr)

	next, ok := nextItem(st)
	if !ok {
		drawLiveDescription(cv, free[blockRows-1], area.Col+area.Width, row+blockRows, st, &surface)

		return
	}

	drawNextLabel(cv, row, &surface)

	lines := trackLines(&next, &surface)
	drawNextBlock(cv, free, area.Col+area.Width, row+1, lines[:])
}
