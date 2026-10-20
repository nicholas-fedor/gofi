// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/help"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// render draws one frame of the given size, with the help overlay over it while it shows. The
// frame's zones say what a click on each part does, and the help overlay covers them all, so a
// click anywhere closes it. Only the full layout draws album covers, so the compact layout's
// views keep their art placeholders, as its board shows them.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
//
// Returns:
//   - *canvas.Canvas: the frame.
func render(width, height int, st *playback.State, vw *view, pal *style.Palette) *canvas.Canvas {
	cv := canvas.New(width, height, pal.Base)

	renderOn(cv, st, vw, pal)

	return cv
}

// renderOn draws the frame [render] draws on a canvas of the frame's size, which it clears
// first.
//
// Parameters:
//   - cv: the canvas, whose size is the window's.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func renderOn(cv *canvas.Canvas, st *playback.State, vw *view, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	mode := layout.For(width, height)

	switch mode {
	case layout.TooSmall:
		drawTooSmall(cv, pal)
	case layout.Full:
		drawFull(cv, st, vw, pal)
	case layout.Compact:
		plain := *vw

		plain.artwork = nil

		drawCompact(cv, st, &plain, pal)
	case layout.Mini:
		drawMini(cv, st, vw, pal)
	default:
		// layout.For returns only the modes above.
	}

	if layout.Browses(mode) {
		area := mainPanelRect(width, height)

		vw.toasts.Draw(cv, &area, pal, toastTag)
		drawDialogs(cv, vw, pal)
	}

	if vw.help.Open && layout.Browses(mode) {
		area := dialogArea(width, height)

		help.Draw(cv, &area, helpGroups(vw), pal)
		cv.Mark(0, 0, width, height, helpCloseZone{})
	}
}

// playerRows returns how many rows the player takes at the bottom of a layout that browses:
// the Now playing panel of the full layout, or the compact player.
//
// Parameters:
//   - mode: the layout, the compact or full one.
//
// Returns:
//   - int: the rows below the area the full layout's dialogs and help overlay show over.
func playerRows(mode layout.Mode) int {
	if mode == layout.Full {
		return nowPlayingRows
	}

	return compactPlayerRows
}
