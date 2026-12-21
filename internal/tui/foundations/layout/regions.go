// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package layout

// Frame geometry, from the 80x24, 120x36, and 200x50 design boards.
const (
	// BlockRows is the height of the player's track info block and of the boxed controls beside
	// it.
	BlockRows = 3
	// compactTop is the compact layout's first row of the main panel, below the header and the tab
	// strip.
	compactTop = 2
	// CompactPlayerRows is the rows of the compact player, which are the divider, the info block,
	// and the progress row.
	CompactPlayerRows = 1 + BlockRows + 1
	// FullTop is the full layout's first row of the sidebar and the panels beside it, below the
	// header.
	FullTop = 1
	// NowPlayingRows is the height of the full layout's Now playing panel, border included.
	NowPlayingRows = 6
	// UpNextWidth is the width of the Up next panel, border included.
	UpNextWidth = 40
)

// Player insets, from the design's layout spec.
const (
	// playerLabelInset is the column of the player divider's label text. Windows wide enough for
	// the label line the player up under it.
	playerLabelInset = Margin + 1
	// LabelMinWidth is the narrowest window whose player divider is labeled "Now playing".
	LabelMinWidth = 80
)

// PanelHeight returns the height of the main panel, border included.
//
// The compact layout keeps the header and the tab strip above it and the player below it, and the
// full layout keeps the header above it and the Now playing panel below it, seven rows in both. The
// sidebar and the Up next panel beside it are as tall.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the panel height.
func PanelHeight(height int) int {
	return height - compactTop - CompactPlayerRows
}

// MainPanel returns where the main panel goes, border included.
//
// In the compact layout that is below the header and the tab strip across the window. In the full
// layout it is below the header right of the sidebar and left of the Up next panel where it shows.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - Rect: the main panel.
func MainPanel(width, height int) Rect {
	if For(width, height) != Full {
		return Rect{Col: 0, Row: compactTop, Width: width, Height: PanelHeight(height)}
	}

	main := width - SidebarWidth
	if ShowsUpNext(width, height) {
		main -= UpNextWidth
	}

	return Rect{Col: SidebarWidth, Row: FullTop, Width: main, Height: PanelHeight(height)}
}

// PlayerInset returns the empty cells at each side of the player and the queue.
//
// Parameters:
//   - width: the window width.
//
// Returns:
//   - int: the label inset where the divider is labeled, or the margin.
func PlayerInset(width int) int {
	if width >= LabelMinWidth {
		return playerLabelInset
	}

	return Margin
}
