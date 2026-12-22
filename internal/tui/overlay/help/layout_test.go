// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// boardBox returns where the help overlay board draws the overlay, border included.
//
// Returns:
//   - layout.Rect: the box.
func boardBox() layout.Rect {
	return layout.Rect{Col: 14, Row: 5, Width: 92, Height: 20}
}

// boardArea returns the area the overlay centers in on the board, the window above the player.
//
// Returns:
//   - layout.Rect: the area.
func boardArea() layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}
}

// TestFit covers how the overlay fits its area:
//   - the board's spacing where it fits.
//   - packed columns, and packed columns one cell apart.
//   - fewer columns.
//   - a box cut to a short or narrow area.
//   - centering in an area that does not start at the corner.
func TestFit(t *testing.T) {
	t.Parallel()

	// tests lists each area with the box and columns the overlay takes in it.
	tests := []struct {
		// name names the case.
		name string
		// area is where the overlay centers.
		area layout.Rect
		// want is the overlay's box.
		want layout.Rect
		// columns is how many columns the groups fill.
		columns int
		// footer is how many lines the mouse line takes.
		footer int
	}{
		{name: "board", area: boardArea(), want: boardBox(), columns: 3, footer: 2},
		{
			name: "offset", area: layout.Rect{Col: 10, Row: 5, Width: 100, Height: 20}, want: boardBox(), columns: 3,
			footer: 2,
		},
		{
			name: "packed", area: layout.Rect{Col: 0, Row: 0, Width: 80, Height: 22}, want: layout.Rect{Col: 0, Row: 1, Width: 79, Height: 20},
			columns: 3, footer: 2,
		},
		{
			name: "tight", area: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 30},
			want: layout.Rect{Col: 1, Row: 8, Width: 77, Height: 20}, columns: 3, footer: 2,
		},
		{
			name: "two columns", area: layout.Rect{Col: 0, Row: 0, Width: 60, Height: 34},
			want: layout.Rect{Col: 2, Row: 1, Width: 55, Height: 32}, columns: 2, footer: 3,
		},
		{
			name: "one column", area: layout.Rect{Col: 0, Row: 0, Width: 37, Height: 20},
			want: layout.Rect{Col: 3, Row: 0, Width: 30, Height: 20}, columns: 1, footer: 6,
		},
		{
			name: "narrower than a column", area: layout.Rect{Col: 0, Row: 0, Width: 20, Height: 10},
			want: layout.Rect{Col: 0, Row: 0, Width: 20, Height: 10}, columns: 1, footer: 6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			placed := fit(&tt.area, boardGroups())

			assert.Equal(t, tt.want, placed.box)
			assert.Len(t, placed.columns, tt.columns)
			assert.Len(t, placed.footer, tt.footer)
		})
	}
}

// TestWrapFooter covers the mouse line wrapping between its parts, and the close hint taking a line
// of its own when the last line has no room for it.
func TestWrapFooter(t *testing.T) {
	t.Parallel()

	full := "Mouse: click selects · double-click plays · right-click opens a menu · scroll · click the bar to seek"

	assert.Equal(t, []string{full}, wrapFooter(200))
	assert.Equal(t, []string{full, ""}, wrapFooter(canvas.Width(full)), "no room for the close hint")
	assert.Equal(t, []string{
		"Mouse: click selects · double-click plays · right-click opens a menu · scroll", "click the bar to seek",
	}, wrapFooter(87))
	assert.Equal(t, []string{
		"Mouse: click selects · double-click plays", "right-click opens a menu · scroll · click the bar to seek", "",
	}, wrapFooter(60))
}

// TestFitFourGroups covers a view's own group after the global table, where four groups take four
// columns at the board's width.
func TestFitFourGroups(t *testing.T) {
	t.Parallel()

	view := keymap.Group{Title: "SOURCES", Entries: []keymap.Entry{{Caps: "a", Text: "add", Keys: []string{"a"}}}}
	area := boardArea()

	assert.Len(t, fit(&area, append(boardGroups(), view)).columns, 4)
}
