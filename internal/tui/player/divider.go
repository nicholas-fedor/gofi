// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// NowViewZone is the cover art and the track's info block, which open the Now playing view.
type NowViewZone struct{}

// QueueViewZone is the next track at the right of a player and the Next label above it, which
// open the Queue view.
type QueueViewZone struct{}

// Divider labels.
const (
	// NowPlayingLabel names the player at the left of the divider.
	NowPlayingLabel = " Now playing "
	// nextLabel names the next track at the right of the divider.
	nextLabel = " Next "
)

// DrawDivider draws the rule above the player, labeled "Now playing" when the window is wide.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the rule.
//   - pal: the styles to draw with.
func DrawDivider(cv *canvas.Canvas, row int, pal *style.Palette) {
	width := cv.Width()

	style.DrawRule(cv, 0, row, width, pal.Border)

	if width >= layout.LabelMinWidth {
		cv.Text(layout.Margin, row, NowPlayingLabel, pal.MutedBold, -1)
	}
}

// DrawNextLabel labels the divider "Next" at the right, mirroring "Now playing" at the left. The
// label opens the Queue view, as the next track below it does.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the divider.
//   - pal: the styles to draw with.
func DrawNextLabel(cv *canvas.Canvas, row int, pal *style.Palette) {
	col := cv.Width() - layout.Margin - canvas.Width(nextLabel)

	cv.Text(col, row, nextLabel, pal.MutedBold, -1)
	cv.Mark(col, row, canvas.Width(nextLabel), 1, QueueViewZone{})
}
