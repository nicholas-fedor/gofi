// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

// layoutMode is which of the design's layouts a window size gets.
type layoutMode int

// Layout modes, from the design's breakpoints.
const (
	// modeTooSmall shows the window too small message.
	modeTooSmall layoutMode = iota + 1
	// modeMini shows the bottom-anchored player with the queue above it.
	modeMini
	// modeCompact shows the tab strip, one panel and the compact player.
	modeCompact
	// modeFull shows the sidebar, the main panel and the Now playing panel, with the Up next
	// panel on the right of wide windows.
	modeFull
)

// Breakpoints of the compact and full layouts.
const (
	// compactMinWidth is the narrowest window with the compact layout.
	compactMinWidth = 80
	// compactMinHeight is the lowest window with the compact layout.
	compactMinHeight = 24
	// fullMinWidth is the narrowest window with the full layout.
	fullMinWidth = 120
	// fullMinHeight is the lowest window with the full layout.
	fullMinHeight = 28
	// upNextMinWidth is the narrowest window whose full layout adds the Up next panel.
	upNextMinWidth = 180
)

// modeFor picks the layout for a window size.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - layoutMode: the layout that fits.
func modeFor(width, height int) layoutMode {
	switch {
	case width < minWidth || height < minHeight:
		return modeTooSmall
	case width >= fullMinWidth && height >= fullMinHeight:
		return modeFull
	case width >= compactMinWidth && height >= compactMinHeight:
		return modeCompact
	default:
		return modeMini
	}
}

// browses reports whether a layout shows the main panel, which the tab keys, the source menu and
// the Search view need.
//
// Parameters:
//   - mode: the layout.
//
// Returns:
//   - bool: true for the compact and full layouts.
func browses(mode layoutMode) bool {
	return mode == modeCompact || mode == modeFull
}

// showsUpNext reports whether a window gets the Up next panel beside the main panel.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - bool: true for a full layout at least upNextMinWidth cells wide.
func showsUpNext(width, height int) bool {
	return modeFor(width, height) == modeFull && width >= upNextMinWidth
}

// mainPanelRect returns where the main panel goes, border included: below the header and the tab
// strip across the window in the compact layout, and below the header right of the sidebar in
// the full layout.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - rect: the main panel.
func mainPanelRect(width, height int) rect {
	if modeFor(width, height) != modeFull {
		return rect{col: 0, row: compactTop, width: width, height: panelHeight(height)}
	}

	return rect{col: sidebarWidth, row: fullTop, width: mainPanelWidth(width, height), height: panelHeight(height)}
}

// mainPanelWidth returns the width of the main panel, border included: the whole window in the
// compact layout, and in the full layout the window less the sidebar, and less the Up next panel
// where it shows.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - int: the panel width.
func mainPanelWidth(width, height int) int {
	if modeFor(width, height) != modeFull {
		return width
	}

	main := width - sidebarWidth
	if showsUpNext(width, height) {
		main -= upNextWidth
	}

	return main
}
