// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package box

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestKeptRows covers the rows of a dialog that are left in a short area:
//   - every row while it fits.
//   - then all but its gaps in their order, never its borders and each gap once.
//   - then all but its lowest rows above the bottom border.
func TestKeptRows(t *testing.T) {
	t.Parallel()

	// tests lists each dialog height, room, and gaps with the rows kept.
	tests := []struct {
		// name names the case.
		name string
		// gaps are the dialog's gaps.
		gaps []int
		// want are the rows kept.
		want []int
		// height and room are the dialog's height and the rows that fit.
		height, room int
	}{
		{name: "fits", height: 5, room: 6, gaps: []int{2}, want: []int{0, 1, 2, 3, 4}},
		{name: "gaps in order", height: 10, room: 8, gaps: []int{5, 1, 3}, want: []int{0, 2, 3, 4, 6, 7, 8, 9}},
		{
			name: "borders and repeats", height: 10, room: 8, gaps: []int{0, 9, 5, 5, 4},
			want: []int{0, 1, 2, 3, 6, 7, 8, 9},
		},
		{name: "cut above the bottom", height: 10, room: 6, gaps: []int{5}, want: []int{0, 1, 2, 3, 4, 9}},
		{name: "one row", height: 10, room: 1, gaps: nil, want: []int{0}},
		{name: "no room", height: 10, room: 0, gaps: nil, want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, KeptRows(tt.height, tt.room, tt.gaps))
		})
	}
}

// TestDrawFittedFits covers a dialog that fits its area. It draws whole in the area's middle and
// draws over itself on its box.
func TestDrawFittedFits(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(12, 8, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 12, Height: 8}
	shown := &gappedDialog{over: nil, gaps: []int{2}, width: 8, height: 6}

	DrawFitted(cv, &area, shown, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "  ╭─ F… ─╮  ", rows[1], "the box shows from the second row")
	require.NotNil(t, shown.over)
	assert.Equal(t, layout.Rect{Col: 2, Row: 1, Width: 8, Height: 6}, *shown.over)
}

// TestDrawFittedDropsGaps covers a dialog taller than its area. It loses its gaps first and then
// its lowest rows above the bottom border. It keeps to the area and draws over the box as it
// shows.
func TestDrawFittedDropsGaps(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(12, 6, pal.Base)
	area := layout.Rect{Col: 0, Row: 1, Width: 12, Height: 5}
	shown := &gappedDialog{over: nil, gaps: []int{3}, width: 8, height: 7}

	DrawFitted(cv, &area, shown, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, strings.Repeat(" ", 12), rows[0], "the dialog keeps to the area")
	assert.True(t, strings.HasPrefix(rows[1], "  ╭"), rows[1])
	assert.Equal(t, "  │1     │  ", rows[2])
	assert.Equal(t, "  │2     │  ", rows[3])
	assert.Equal(t, "  │4     │  ", rows[4], "the gap at row 3 is left out")
	assert.True(t, strings.HasPrefix(rows[5], "  ╰"), rows[5])
	require.NotNil(t, shown.over)
	assert.Equal(t, layout.Rect{Col: 2, Row: 1, Width: 8, Height: 5}, *shown.over)
}

// TestDrawFittedWithoutGaps covers a dialog that lists no gaps losing its lowest rows above its
// bottom border in a short area.
func TestDrawFittedWithoutGaps(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(12, 4, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 12, Height: 4}
	shown := &fakeDialog{over: nil, gaps: nil, width: 8, height: 6}

	DrawFitted(cv, &area, shown, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "  │1     │  ", rows[1])
	assert.Equal(t, "  │2     │  ", rows[2])
	assert.True(t, strings.HasPrefix(rows[3], "  ╰"), rows[3])
}
