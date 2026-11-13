// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// UpNextRows returns how many entries the Up next panel shows: its rows inside the border.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the rows.
func UpNextRows(height int) int {
	return layout.PanelHeight(height) - style.BorderCells
}

// DialogArea returns the part of the window the dialogs and the help overlay show over. In the
// compact layout it is the inside of the main panel, below the header and the tab strip, so a box
// never mixes its corners with the panel's. In the full layout it is every row above the Now
// playing panel, across the whole width, as the boards place them. In a smaller window it is every
// row above the player.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - layout.Rect: the area.
func DialogArea(width, height int) layout.Rect {
	mode := layout.For(width, height)
	if mode == layout.Compact {
		panel := layout.MainPanel(width, height)

		return layout.Rect{
			Col: panel.Col + 1, Row: panel.Row + 1, Width: panel.Width - style.BorderCells,
			Height: panel.Height - style.BorderCells,
		}
	}

	below := layout.CompactPlayerRows
	if mode == layout.Full {
		below = layout.NowPlayingRows
	}

	return layout.Rect{Col: 0, Row: 0, Width: width, Height: height - below}
}
