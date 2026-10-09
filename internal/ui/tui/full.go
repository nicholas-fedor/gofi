// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Full layout geometry, from the 120x36 and 200x50 design boards.
const (
	// fullTop is the first row of the sidebar and the panels beside it, below the header.
	fullTop = 1
	// sidebarWidth is the width of the sidebar, border included.
	sidebarWidth = 24
	// upNextWidth is the width of the Up next panel, border included.
	upNextWidth = 40
	// nowPlayingRows is the height of the Now playing panel, border included.
	nowPlayingRows = 6
	// fullBoxWidth is the width of the search box, which the full layout centers on the window.
	fullBoxWidth = 44
)

// drawFull draws the full layout: the header, the sidebar, the open view's panel or the Search
// view, the Up next panel on the right of wide windows, and the Now playing panel across the
// bottom. The window's background is the surface color, and the main panel keeps the darker
// background.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawFull(cv *canvas.Canvas, st *playback.State, vw *view, pal *palette) {
	width, height := cv.Width(), cv.Height()
	box := boxOf(vw)
	place := rect{col: (width - fullBoxWidth) / halves, row: 0, width: fullBoxWidth, height: 1}

	cv.Fill(0, 0, width, height, pal.style(theme.Text, theme.Surface, false))
	drawHeader(cv, crumbsOf(vw), &box, &place, pal)

	rows := panelHeight(height)
	mainWidth := width - sidebarWidth

	drawSidebar(cv, &rect{col: 0, row: fullTop, width: sidebarWidth, height: rows}, st, vw, pal)

	if showsUpNext(width, height) {
		mainWidth -= upNextWidth

		drawUpNextPanel(cv, &rect{col: width - upNextWidth, row: fullTop, width: upNextWidth, height: rows}, st, pal)
	}

	drawMainPanel(cv, &rect{col: sidebarWidth, row: fullTop, width: mainWidth, height: rows}, st, vw, pal)
	drawNowPlaying(cv, height-nowPlayingRows, st, vw, pal)
}
