// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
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
//   - zones: the zones the controls, the volume and the progress bar take clicks with.
//   - pal: the styles to draw with.
func DrawLine(
	cv *canvas.Canvas, row int, tr Transport, st *playback.State, icons *artwork.ModeIcons, zones *Zones,
	pal *style.Palette,
) {
	width, height := cv.Width(), cv.Height()
	inset := layout.PlayerInset(width)

	DrawInfoLine(cv, inset, row, width-inset-inset, st, pal)
	drawTransport(cv, tr, st, icons, zones, pal)
	drawEndVolume(cv, tr, width-inset, st, zones, pal)
	drawProgress(cv, inset, height-1, width-inset-inset, st, zones, pal)
}

// DrawShort draws the player of windows too low for the queue. From six rows, it draws the info
// line, then the controls, then the progress row. From seven rows, a blank row goes between
// them. Five rows show the times beside the controls instead of the progress row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - zones: the zones the controls, the volume and the progress bar take clicks with.
//   - pal: the styles to draw with.
func DrawShort(cv *canvas.Canvas, st *playback.State, zones *Zones, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	inset := layout.PlayerInset(width)

	// Row 0 is padding, and so is the last row.
	const infoRow = 1

	DrawInfoLine(cv, inset, infoRow, width-inset-inset, st, pal)

	tr := Transport{Center: width / layout.Halves, Row: shortControlsRow, Gap: ModeGap, Boxed: false, Icons: false}
	drawTransport(cv, tr, st, nil, zones, pal)

	if height == layout.MinHeight {
		drawTimes(cv, tr, inset, width-inset, st, pal)

		return
	}

	drawEndVolume(cv, tr, width-inset, st, zones, pal)
	drawProgress(cv, inset, height-1-1, width-inset-inset, st, zones, pal)
}
