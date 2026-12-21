// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package layout

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestModeFor covers the design's breakpoints:
//   - full from 120x28.
//   - compact from 80x24 below that.
//   - the mini player down to 30x5.
//   - the too small message below it.
//
// The Up next panel joins the full layout from 180 columns.
func TestModeFor(t *testing.T) {
	t.Parallel()

	// tests lists a window size with the layout it gets and whether the Up next panel shows.
	tests := []struct {
		width, height int
		mode          Mode
		upNext        bool
	}{
		{width: 29, height: 5, mode: TooSmall, upNext: false},
		{width: 30, height: 4, mode: TooSmall, upNext: false},
		{width: 30, height: 5, mode: Mini, upNext: false},
		{width: 79, height: 24, mode: Mini, upNext: false},
		{width: 80, height: 23, mode: Mini, upNext: false},
		{width: 120, height: 10, mode: Mini, upNext: false},
		{width: 80, height: 24, mode: Compact, upNext: false},
		{width: 119, height: 28, mode: Compact, upNext: false},
		{width: 120, height: 27, mode: Compact, upNext: false},
		{width: 200, height: 27, mode: Compact, upNext: false},
		{width: 120, height: 28, mode: Full, upNext: false},
		{width: 120, height: 36, mode: Full, upNext: false},
		{width: 179, height: 50, mode: Full, upNext: false},
		{width: 180, height: 28, mode: Full, upNext: true},
		{width: 200, height: 50, mode: Full, upNext: true},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.mode, For(tt.width, tt.height))
			assert.Equal(t, tt.upNext, ShowsUpNext(tt.width, tt.height))
		})
	}
}

// TestBrowses covers the layouts that draw the main panel, which the tab keys, the source menu, and
// the Search view need.
func TestBrowses(t *testing.T) {
	t.Parallel()

	assert.True(t, Browses(Compact))
	assert.True(t, Browses(Full))
	assert.False(t, Browses(Mini))
	assert.False(t, Browses(TooSmall))
}

// TestWide covers the panels as wide as the full layout's narrowest main panel or wider, and the
// narrower ones.
func TestWide(t *testing.T) {
	t.Parallel()

	assert.True(t, Wide(FullMinWidth-SidebarWidth))
	assert.True(t, Wide(200))
	assert.False(t, Wide(FullMinWidth-SidebarWidth-1))
	assert.False(t, Wide(compactMinWidth))
}

// TestRectHolds covers the cells a rectangle contains. Its corners are inside, and the first cells
// past its right and bottom edges are outside.
func TestRectHolds(t *testing.T) {
	t.Parallel()

	r := Rect{Col: 2, Row: 3, Width: 4, Height: 5}

	assert.True(t, r.Holds(2, 3))
	assert.True(t, r.Holds(5, 7))
	assert.False(t, r.Holds(6, 3), "past the right edge")
	assert.False(t, r.Holds(2, 8), "past the bottom edge")
	assert.False(t, r.Holds(1, 3), "before the left edge")
}
