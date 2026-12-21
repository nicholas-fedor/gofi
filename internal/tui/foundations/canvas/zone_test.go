// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestMarkClips covers Mark clipping a zone to the canvas. It also covers Mark leaving out a zone
// with no cell on it: one past an edge, one of no width, and one of no height.
func TestMarkClips(t *testing.T) {
	t.Parallel()

	c := New(10, 4, Style{})
	c.Mark(-2, -1, 5, 3, "corner")
	c.Mark(8, 3, 5, 5, "edge")
	c.Mark(10, 0, 2, 2, "right of the canvas")
	c.Mark(0, 4, 2, 2, "below the canvas")
	c.Mark(3, 1, 0, 2, "no width")
	c.Mark(3, 1, 2, 0, "no height")

	assert.Equal(t, Zones{
		{Tag: "corner", Cells: layout.Rect{Col: 0, Row: 0, Width: 3, Height: 2}},
		{Tag: "edge", Cells: layout.Rect{Col: 8, Row: 3, Width: 2, Height: 1}},
	}, c.Zones())
}

// TestMarkHover covers MarkHover recording a zone that lifts, clipped as Mark clips, beside one
// that does not.
func TestMarkHover(t *testing.T) {
	t.Parallel()

	c := New(10, 4, Style{})
	c.Mark(0, 0, 10, 1, "panel")
	c.MarkHover(-1, 1, 4, 1, "row")

	assert.Equal(t, Zones{
		{Tag: "panel", Cells: layout.Rect{Col: 0, Row: 0, Width: 10, Height: 1}, Hover: false},
		{Tag: "row", Cells: layout.Rect{Col: 0, Row: 1, Width: 3, Height: 1}, Hover: true},
	}, c.Zones())
}

// TestZonesAt covers looking up a cell:
//   - a cell finds the zone marked last over it.
//   - a cell outside every zone finds none.
//   - each edge of a zone is inside it, while the cell past it is not.
func TestZonesAt(t *testing.T) {
	t.Parallel()

	c := New(20, 10, Style{})
	c.Mark(0, 0, 20, 10, "under")
	c.Mark(5, 2, 4, 3, "over")
	c.Mark(15, 8, 2, 1, "small")

	zones := c.Zones()

	// tests lists each cell with the tag of the zone it hits.
	tests := []struct {
		want     string
		col, row int
	}{
		{col: 5, row: 2, want: "over"},
		{col: 8, row: 4, want: "over"},
		{col: 9, row: 4, want: "under"},
		{col: 8, row: 5, want: "under"},
		{col: 4, row: 2, want: "under"},
		{col: 16, row: 8, want: "small"},
		{col: 0, row: 0, want: "under"},
	}

	for _, tt := range tests {
		zone, ok := zones.At(tt.col, tt.row)
		require.True(t, ok, "cell %d,%d", tt.col, tt.row)
		assert.Equal(t, tt.want, zone.Tag, "cell %d,%d", tt.col, tt.row)
	}

	_, ok := zones.At(20, 0)
	assert.False(t, ok, "a cell right of the canvas")

	_, ok = zones.At(-1, 3)
	assert.False(t, ok, "a cell left of the canvas")

	_, ok = Zones(nil).At(0, 0)
	assert.False(t, ok, "no zones")
}

// TestZonesCopy covers Zones returning a copy, which leaves a frame's zones as drawn while the
// canvas marks more.
func TestZonesCopy(t *testing.T) {
	t.Parallel()

	c := New(4, 4, Style{})
	c.Mark(0, 0, 1, 1, 1)

	first := c.Zones()
	first[0].Tag = 2

	c.Mark(1, 1, 1, 1, 3)

	assert.Equal(t, Zones{{Tag: 1, Cells: layout.Rect{Col: 0, Row: 0, Width: 1, Height: 1}}, {Tag: 3, Cells: layout.Rect{Col: 1, Row: 1, Width: 1, Height: 1}}},
		c.Zones())
	assert.Empty(t, New(4, 4, Style{}).Zones(), "a new canvas has no zones")
}
