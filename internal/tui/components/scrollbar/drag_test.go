// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrollbar

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// barZone returns the zone of a bar of 20 cells from row 2, over a list of 200 rows of which 20
// show from first. Its thumb covers 2 cells.
//
// Parameters:
//   - first: the first row that shows.
//
// Returns:
//   - canvas.Zone: the zone.
func barZone(first int) canvas.Zone {
	return canvas.Zone{
		Tag:   Zone{ID: barID{}, First: first, Visible: 20, Total: 200},
		Cells: layout.Rect{Col: 9, Row: 2, Width: 1, Height: 20},
	}
}

// TestDragThumb covers a press on the thumb, which keeps the window as it is and grabs the thumb
// where it was pressed. Moving the pointer then moves the thumb with it, a row at a time, and a
// move within the same row asks for nothing. The release ends the drag.
func TestDragThumb(t *testing.T) {
	t.Parallel()

	var drag Drag

	zone := barZone(0)

	to, ok := drag.Start(&zone, 3)
	require.True(t, ok)
	assert.Equal(t, To{ID: barID{}, First: 0, Visible: 20}, to, "the second cell of the thumb, at the top")
	assert.True(t, drag.On())

	_, ok = drag.Move(3)
	assert.False(t, ok, "the same row")

	to, ok = drag.Move(13)
	require.True(t, ok)
	assert.Equal(t, To{ID: barID{}, First: 100, Visible: 20}, to, "the thumb's top 10 cells down the track")

	to, _ = drag.Move(30)
	assert.Equal(t, 180, to.First, "the last window")

	drag.End()
	assert.False(t, drag.On())

	_, ok = drag.Move(10)
	assert.False(t, ok, "no drag after the release")
}

// TestDragJump covers a press on the track away from the thumb, which jumps so the thumb is
// centered under the pointer and grabbed there.
func TestDragJump(t *testing.T) {
	t.Parallel()

	var drag Drag

	zone := barZone(0)

	to, ok := drag.Start(&zone, 21)
	require.True(t, ok)
	assert.Equal(t, To{ID: barID{}, First: 180, Visible: 20}, to, "the track's last cell")

	to, ok = drag.Move(12)
	require.True(t, ok)
	assert.Equal(t, 90, to.First, "the thumb stays grabbed at its second cell")
}

// TestDragOther covers a press on a zone that is no scrollbar's, which starts no drag.
func TestDragOther(t *testing.T) {
	t.Parallel()

	var drag Drag

	_, ok := drag.Start(&canvas.Zone{Tag: "row", Cells: layout.Rect{Col: 0, Row: 0, Width: 1, Height: 1}}, 0)
	assert.False(t, ok)
	assert.False(t, drag.On())
}
