// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
)

// Frame geometry, from the 80x24, 120x36 and 200x50 design boards.
const (
	// compactTop is the compact layout's first row of the main panel, below the header and the
	// tab strip.
	compactTop = 2
	// compactPlayerRows is the compact player: the divider, the info block and the progress row.
	compactPlayerRows = 1 + player.BlockRows + 1
	// fullTop is the full layout's first row of the sidebar and the panels beside it, below the
	// header.
	fullTop = 1
	// nowPlayingRows is the height of the full layout's Now playing panel, border included.
	nowPlayingRows = 6
	// upNextWidth is the width of the Up next panel, border included.
	upNextWidth = 40
)

// PanelHeight returns the height of the main panel, border included. The compact layout keeps
// the header and the tab strip above it and the player below it, and the full layout keeps the
// header above it and the Now playing panel below it. Both take seven rows. The sidebar and the
// Up next panel beside it are as tall.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the panel height.
func PanelHeight(height int) int {
	return height - compactTop - compactPlayerRows
}

// MainPanel returns where the main panel goes, border included: below the header and the tab
// strip across the window in the compact layout, and below the header right of the sidebar in
// the full layout, left of the Up next panel where it shows.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - layout.Rect: the main panel.
func MainPanel(width, height int) layout.Rect {
	if layout.For(width, height) != layout.Full {
		return layout.Rect{Col: 0, Row: compactTop, Width: width, Height: PanelHeight(height)}
	}

	main := width - layout.SidebarWidth
	if layout.ShowsUpNext(width, height) {
		main -= upNextWidth
	}

	return layout.Rect{Col: layout.SidebarWidth, Row: fullTop, Width: main, Height: PanelHeight(height)}
}

// UpNextRows returns how many entries the Up next panel shows: its rows inside the border.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the rows.
func UpNextRows(height int) int {
	return PanelHeight(height) - style.BorderCells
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
		panel := MainPanel(width, height)

		return layout.Rect{
			Col: panel.Col + 1, Row: panel.Row + 1, Width: panel.Width - style.BorderCells,
			Height: panel.Height - style.BorderCells,
		}
	}

	below := compactPlayerRows
	if mode == layout.Full {
		below = nowPlayingRows
	}

	return layout.Rect{Col: 0, Row: 0, Width: width, Height: height - below}
}
