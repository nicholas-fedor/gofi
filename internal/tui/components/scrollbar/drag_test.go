// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrollbar

import (
	"testing"

	tea "charm.land/bubbletea/v2"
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

// cells returns the place of a row in a terminal that reports whole cells.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - Y: the place.
func cells(row int) Y {
	return Y{Pos: row, Parts: 1}
}

// TestDragPixels covers a drag in a terminal that reports the pointer in pixels, 20 to a row. The
// thumb's 2 cells move over the track's spare 18, so a pixel moves the window half a row where a
// cell moves it 10. A move that rounds to the same window asks for nothing.
func TestDragPixels(t *testing.T) {
	t.Parallel()

	var drag Drag

	zone := barZone(0)
	press := Y{Pos: 3*20 + 5, Parts: 20}

	to, ok := drag.Start(&zone, press)
	require.True(t, ok)
	assert.Equal(t, 0, to.First, "a press on the thumb keeps the window")

	to, ok = drag.Move(Y{Pos: press.Pos + 2, Parts: 20})
	require.True(t, ok)
	assert.Equal(t, 1, to.First)

	to, ok = drag.Move(Y{Pos: press.Pos + 3, Parts: 20})
	require.True(t, ok)
	assert.Equal(t, 2, to.First)

	_, ok = drag.Move(Y{Pos: press.Pos + 4, Parts: 20})
	assert.False(t, ok, "the window stays as it is")

	to, _ = drag.Move(Y{Pos: press.Pos + 20, Parts: 20})
	assert.Equal(t, 10, to.First, "a whole row down moves it as a cell does")
}

// TestDragThumb covers a press on the thumb in a terminal that reports whole cells. The press
// keeps the window as it is and grabs the thumb where it was pressed. Moving the pointer then
// moves the thumb with it, a row at a time, as a window the list shows without loading it. A move
// that leaves the window as it is asks for nothing. The window where the thumb rests is the one to
// load. The release ends the drag.
func TestDragThumb(t *testing.T) {
	t.Parallel()

	var drag Drag

	zone := barZone(0)

	to, ok := drag.Start(&zone, cells(3))
	require.True(t, ok)
	assert.Equal(t, To{ID: barID{}, First: 0, Visible: 20}, to, "the second cell of the thumb, at the top")
	assert.True(t, drag.On())

	_, ok = drag.Move(cells(3))
	assert.False(t, ok, "the same row")

	to, ok = drag.Move(cells(13))
	require.True(t, ok)
	assert.Equal(t, To{ID: barID{}, First: 100, Visible: 20, Moving: true}, to, "the thumb's top 10 cells down the track")
	assert.Equal(t, To{ID: barID{}, First: 100, Visible: 20, Moving: false}, drag.Rest(), "the window where it rests")

	to, _ = drag.Move(cells(30))
	assert.Equal(t, 180, to.First, "the last window")

	drag.End()
	assert.False(t, drag.On())

	_, ok = drag.Move(cells(10))
	assert.False(t, ok, "no drag after the release")
}

// TestDragJump covers a press on the track away from the thumb, which jumps so the thumb is
// centered under the pointer and grabbed there.
func TestDragJump(t *testing.T) {
	t.Parallel()

	var drag Drag

	zone := barZone(0)

	to, ok := drag.Start(&zone, cells(21))
	require.True(t, ok)
	assert.Equal(t, To{ID: barID{}, First: 180, Visible: 20}, to, "the track's last cell")

	to, ok = drag.Move(cells(12))
	require.True(t, ok)
	assert.Equal(t, 90, to.First, "the thumb stays grabbed at its second cell")
}

// TestDragOther covers a press on a zone that is no scrollbar's, which starts no drag.
func TestDragOther(t *testing.T) {
	t.Parallel()

	var drag Drag

	_, ok := drag.Start(&canvas.Zone{Tag: "row", Cells: layout.Rect{Col: 0, Row: 0, Width: 1, Height: 1}}, cells(0))
	assert.False(t, ok)
	assert.False(t, drag.On())
}

// TestLoad covers a window loading what it misses only once the thumb rests: a press or a rest
// loads, and a move does not.
func TestLoad(t *testing.T) {
	t.Parallel()

	loads := 0
	load := func() tea.Cmd {
		loads++

		return func() tea.Msg { return nil }
	}

	assert.Nil(t, To{ID: barID{}, First: 0, Visible: 20, Moving: true}.Load(load))
	assert.Zero(t, loads, "a moving thumb loads nothing")

	assert.NotNil(t, To{ID: barID{}, First: 0, Visible: 20, Moving: false}.Load(load))
	assert.Equal(t, 1, loads)
}
