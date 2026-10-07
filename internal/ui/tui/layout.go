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
)

// Breakpoints of the compact layout.
const (
	// compactMinWidth is the narrowest window with the compact layout.
	compactMinWidth = 80
	// compactMinHeight is the lowest window with the compact layout.
	compactMinHeight = 24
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
	case width >= compactMinWidth && height >= compactMinHeight:
		return modeCompact
	default:
		return modeMini
	}
}
