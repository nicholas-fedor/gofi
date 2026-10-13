// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLayoutHelp covers how the overlay fits its area: the board's spacing where it fits, packed
// columns, packed columns a single cell apart, fewer columns, a box cut to a short or narrow area, and centering in an area that does
// not start at the corner.
func TestLayoutHelp(t *testing.T) {
	t.Parallel()

	// tests lists each area with the box and columns the overlay takes in it.
	tests := []struct {
		// name names the case.
		name string
		// area is where the overlay centers.
		area rect
		// want is the overlay's box.
		want rect
		// columns is how many columns the groups fill.
		columns int
		// footer is how many lines the mouse line takes.
		footer int
	}{
		{name: "board", area: helpBoardArea(), want: helpBoardBox(), columns: 3, footer: 1},
		{
			name: "offset", area: rect{col: 10, row: 5, width: 100, height: 20}, want: helpBoardBox(), columns: 3,
			footer: 1,
		},
		{
			name: "packed", area: rect{col: 0, row: 0, width: 80, height: 19}, want: rect{col: 0, row: 1, width: 79, height: 17},
			columns: 3, footer: 2,
		},
		{
			name: "tight", area: rect{col: 1, row: 3, width: 78, height: 30},
			want: rect{col: 1, row: 9, width: 77, height: 17}, columns: 3, footer: 2,
		},
		{
			name: "two columns", area: rect{col: 0, row: 0, width: 60, height: 30},
			want: rect{col: 2, row: 2, width: 55, height: 25}, columns: 2, footer: 2,
		},
		{
			name: "one column", area: rect{col: 0, row: 0, width: 37, height: 20},
			want: rect{col: 3, row: 0, width: 30, height: 20}, columns: 1, footer: 5,
		},
		{
			name: "narrower than a column", area: rect{col: 0, row: 0, width: 20, height: 10},
			want: rect{col: 0, row: 0, width: 20, height: 10}, columns: 1, footer: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			layout := layoutHelp(&tt.area, helpGroups())

			assert.Equal(t, tt.want, layout.box)
			assert.Len(t, layout.columns, tt.columns)
			assert.Len(t, layout.footer, tt.footer)
		})
	}
}

// TestWrapHelpFooter covers the mouse line wrapping between its parts, and the close hint taking
// a line of its own when the last line has no room for it.
func TestWrapHelpFooter(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"Mouse: click selects · double-click plays · scroll · click the bar to seek"},
		wrapHelpFooter(87))
	assert.Equal(t, []string{"Mouse: click selects · double-click plays · scroll · click the bar to seek", ""},
		wrapHelpFooter(85))
	assert.Equal(t, []string{"Mouse: click selects · double-click plays · scroll", "click the bar to seek"},
		wrapHelpFooter(72))
}
