// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// render draws one frame of the given size.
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
func render(width, height int, st *playback.State, vw *view, pal *palette) *canvas.Canvas {
	cv := canvas.New(width, height, pal.base)

	switch modeFor(width, height) {
	case modeTooSmall:
		drawTooSmall(cv, pal)
	case modeFull:
		drawFull(cv, st, vw, pal)
	case modeCompact:
		drawCompact(cv, st, vw, pal)
	case modeMini:
		drawMini(cv, st, vw, pal)
	default:
		// modeFor returns only the modes above.
	}

	return cv
}
