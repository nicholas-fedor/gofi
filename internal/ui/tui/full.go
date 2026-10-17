// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
// background. The panel with focus draws its border in the focus colors, and the main panel
// draws its own without them while the sidebar or the Up next panel has focus.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawFull(cv *canvas.Canvas, st *playback.State, vw *view, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	box := vw.search.Box()
	place := layout.Rect{Col: (width - fullBoxWidth) / layout.Halves, Row: 0, Width: fullBoxWidth, Height: 1}

	cv.Fill(0, 0, width, height, pal.Style(theme.Text, theme.Surface, false))
	drawHeader(cv, crumbsOf(vw), &box, &place, pal)

	rows := panelHeight(height)

	drawSidebar(cv, &layout.Rect{Col: 0, Row: fullTop, Width: sidebarWidth, Height: rows}, st, vw, pal)

	if layout.ShowsUpNext(width, height) {
		panel := layout.Rect{Col: width - upNextWidth, Row: fullTop, Width: upNextWidth, Height: rows}
		look := player.UpNextLook{Scroll: vw.upNext, Cursor: -1}

		if vw.focus == focusUpNext && vw.nextList != nil {
			look.Cursor = vw.nextList.Position(st)
		}

		player.DrawUpNextPanel(cv, &panel, st, &look, playerZones(), pal)
	}

	main := mainPanelRect(width, height)

	mainPal := *pal

	mainPal.Blurred = vw.focus != focusMain

	drawMainPanel(cv, &main, st, vw, &mainPal)
	drawNowPlaying(cv, height-nowPlayingRows, st, vw, pal)
}
