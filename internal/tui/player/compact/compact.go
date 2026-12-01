// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package compact

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
)

// compactShift moves the compact player's controls this far left of the center column, so the
// controls and the volume after them balance against the Next block.
const compactShift = 3

// Draw draws the compact layout's player at the bottom of the window.
//
// It draws the divider and the player rows, with the next track mirrored on the right. A radio
// station with no entry after it shows its description on the right of the last info row, above
// the stream's format on the live row. The info block opens the Now playing view, and the next
// track opens the Queue view.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: what the player shows.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, playing *player.Playing, pal *style.Palette) {
	width, row := cv.Width(), cv.Height()-layout.CompactPlayerRows
	surface := style.On(pal.Theme, theme.Surface)
	st := playing.State

	cv.Fill(0, row, width, layout.CompactPlayerRows, surface.Base)
	player.DrawDivider(cv, row, &surface)

	area, tr := player.InsetBlock(width, row+1, width/layout.Halves-compactShift)
	free := player.DrawBlock(cv, &area, tr, st, playing.Mark, playing.Icons, &surface)

	player.MarkInfoBlock(cv, area.Col, area.Row, tr, st)

	next, ok := st.Next()
	if !ok {
		end := area.Col + area.Width

		player.DrawLiveDescription(cv, free[layout.BlockRows-1], end, row+layout.BlockRows, st, &surface)

		return
	}

	player.DrawNextLabel(cv, row, &surface)

	lines := caption.TrackLines(&next, &surface)
	player.DrawNextBlock(cv, free, area.Col+area.Width, row+1, lines[:])
}
