// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// One-line player layout, from the design's layout spec.
const (
	// shortControlsRow is the controls row of the windows too low for the queue, below the
	// top padding, the info line and a blank row.
	shortControlsRow = 3
)

// DrawLine draws the one-line player below the divider: the info line, a blank row, the controls
// and the progress row on the last row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the info row.
//   - tr: where the controls go, below the info row.
//   - st: the playback state to show.
//   - icons: the pictures of the mode icons, or nil to keep the glyphs.
//   - pal: the styles to draw with.
func DrawLine(
	cv *canvas.Canvas, row int, tr transport.Transport, st *playback.State, icons *artwork.ModeIcons,
	pal *style.Palette,
) {
	width, height := cv.Width(), cv.Height()
	inset := layout.PlayerInset(width)

	DrawInfoLine(cv, inset, row, width-inset-inset, st, pal)
	transport.Draw(cv, tr, st, icons, pal)
	transport.DrawEndVolume(cv, tr, width-inset, st, pal)
	drawProgress(cv, inset, height-1, width-inset-inset, st, pal)
}

// DrawShort draws the player of windows too low for the queue. From six rows, it draws the info
// line, then the controls, then the progress row. From seven rows, a blank row goes between
// them. Five rows show the times beside the controls instead of the progress row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func DrawShort(cv *canvas.Canvas, st *playback.State, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	inset := layout.PlayerInset(width)

	// Row 0 is padding, and so is the last row.
	const infoRow = 1

	DrawInfoLine(cv, inset, infoRow, width-inset-inset, st, pal)

	tr := transport.Transport{
		Center: width / layout.Halves, Row: shortControlsRow, Gap: transport.ModeGap, Boxed: false, Icons: false,
	}
	transport.Draw(cv, tr, st, nil, pal)

	if height == layout.MinHeight {
		transport.DrawTimes(cv, tr, inset, width-inset, st, pal)

		return
	}

	transport.DrawEndVolume(cv, tr, width-inset, st, pal)
	drawProgress(cv, inset, height-1-1, width-inset-inset, st, pal)
}
