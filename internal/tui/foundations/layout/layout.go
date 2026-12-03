// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package layout

// Mode is which of the design's layouts a window size gets.
type Mode int

// Rect is a rectangle of cells.
type Rect struct {
	// Col is the left column.
	Col int
	// Row is the top row.
	Row int
	// Width is the width in cells.
	Width int
	// Height is the height in cells.
	Height int
}

// Layout modes, from the design's breakpoints.
const (
	// TooSmall shows the window too small message.
	TooSmall Mode = iota + 1
	// Mini shows the bottom-anchored player with the queue above it.
	Mini
	// Compact shows the tab strip, one panel and the compact player.
	Compact
	// Full shows the sidebar, the main panel and the Now playing panel, with the Up next
	// panel on the right of wide windows.
	Full
)

// Breakpoints of the compact and full layouts.
const (
	// compactMinWidth is the narrowest window with the compact layout.
	compactMinWidth = 80
	// compactMinHeight is the lowest window with the compact layout.
	compactMinHeight = 24
	// FullMinWidth is the narrowest window with the full layout.
	FullMinWidth = 120
	// FullMinHeight is the lowest window with the full layout.
	FullMinHeight = 28
	// UpNextMinWidth is the narrowest window whose full layout adds the Up next panel.
	UpNextMinWidth = 180
	// SidebarWidth is the width of the full layout's sidebar, border included, from the 120x36
	// and 200x50 design boards.
	SidebarWidth = 24
)

// Smallest window gofi can draw.
const (
	// MinWidth is the narrowest window gofi can draw.
	MinWidth = 30
	// MinHeight is the lowest window gofi can draw.
	MinHeight = 5
)

// Spacing of the design's layout spec.
const (
	// Margin is the empty space at the left and right edges, in cells.
	Margin = 2
	// Halves divides a width to find its middle column.
	Halves = 2
)

// Holds reports whether a cell lies inside the rectangle.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
//
// Returns:
//   - bool: whether it does.
func (r Rect) Holds(col, row int) bool {
	return col >= r.Col && col < r.Col+r.Width && row >= r.Row && row < r.Row+r.Height
}

// For picks the layout for a window size.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - Mode: the layout that fits.
func For(width, height int) Mode {
	switch {
	case width < MinWidth || height < MinHeight:
		return TooSmall
	case width >= FullMinWidth && height >= FullMinHeight:
		return Full
	case width >= compactMinWidth && height >= compactMinHeight:
		return Compact
	default:
		return Mini
	}
}

// Browses reports whether a layout shows the main panel, which the tab keys, the source menu and
// the Search view need.
//
// Parameters:
//   - mode: the layout.
//
// Returns:
//   - bool: true for the compact and full layouts.
func Browses(mode Mode) bool {
	return mode == Compact || mode == Full
}

// ShowsUpNext reports whether a window gets the Up next panel beside the main panel.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - bool: true for a full layout at least UpNextMinWidth cells wide.
func ShowsUpNext(width, height int) bool {
	return For(width, height) == Full && width >= UpNextMinWidth
}

// Wide reports whether a panel is wide enough for the columns and the picker names of the full
// layout's main panel, as that panel always is.
//
// Parameters:
//   - width: the width of the panel, including its border.
//
// Returns:
//   - bool: whether the panel is at least as wide as the full layout's narrowest main panel.
func Wide(width int) bool {
	return width >= FullMinWidth-SidebarWidth
}
