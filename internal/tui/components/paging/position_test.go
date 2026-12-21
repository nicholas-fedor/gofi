// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestPositionPoint covers moving a cursor to a clicked row, which leaves the rows that show where
// they are, and scrolls a row out of view into it.
func TestPositionPoint(t *testing.T) {
	t.Parallel()

	pos := Position{Cursor: 12, Offset: 0, Free: false}
	pos.Point(5, 10, 30)
	assert.Equal(t, Position{Cursor: 5, Offset: 3, Free: false}, pos, "the rows the cursor kept in view stay")

	pos.Point(20, 10, 30)
	assert.Equal(t, Position{Cursor: 20, Offset: 11, Free: false}, pos)

	pos.Point(20, 25, 30)
	assert.Equal(t, Position{Cursor: 20, Offset: 5, Free: false}, pos, "no blank rows show below the last row")
}

// TestScrolled covers the first visible row, which keeps the cursor in view. It never leaves blank
// rows below the last row while the rows fill the view, such as after the view grew.
func TestScrolled(t *testing.T) {
	t.Parallel()

	// tests lists each scroll position with the first row it gives.
	tests := []struct {
		// name names the case.
		name string
		// offset, cursor, visible, and count are the arguments.
		offset, cursor, visible, count int
		// want is the first visible row.
		want int
	}{
		{name: "the cursor is in view", offset: 4, cursor: 6, visible: 5, count: 20, want: 4},
		{name: "the cursor is above", offset: 4, cursor: 2, visible: 5, count: 20, want: 2},
		{name: "the cursor is below", offset: 4, cursor: 12, visible: 5, count: 20, want: 8},
		{name: "the view grew past the end", offset: 13, cursor: 25, visible: 25, count: 26, want: 1},
		{name: "every row fits", offset: 8, cursor: 9, visible: 30, count: 26, want: 0},
		{name: "no rows fit", offset: 8, cursor: 9, visible: 0, count: 26, want: 0},
		{name: "no rows", offset: 3, cursor: 0, visible: 10, count: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Scrolled(tt.offset, tt.cursor, tt.visible, tt.count))
		})
	}
}

// TestCardRows covers how many grid rows a count of cards fills.
func TestCardRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 0, CardRows(0, 4))
	assert.Equal(t, 1, CardRows(4, 4))
	assert.Equal(t, 2, CardRows(5, 4))
	assert.Equal(t, 0, CardRows(5, 0), "a grid without columns has no rows")
	assert.Equal(t, math.MaxInt/4+1, CardRows(math.MaxInt, 4), "no bound stays without one")
}

// TestMoved covers cursor movement clamping to the list.
func TestMoved(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                       string
		key                        string
		cursor, count, page, wants int
	}{
		{name: "down", key: "j", cursor: 0, count: 3, page: 0, wants: 1},
		{name: "down at the end", key: "down", cursor: 2, count: 3, page: 0, wants: 2},
		{name: "up at the top", key: "up", cursor: 0, count: 3, page: 0, wants: 0},
		{name: "end", key: "end", cursor: 0, count: 3, page: 0, wants: 2},
		{name: "home", key: "home", cursor: 2, count: 3, page: 0, wants: 0},
		{name: "page down past the end", key: "pgdown", cursor: 1, count: 3, page: 10, wants: 2},
		{name: "page up past the top", key: "pgup", cursor: 1, count: 3, page: 10, wants: 0},
		{name: "empty list", key: "j", cursor: 4, count: 0, page: 0, wants: 0},
		{name: "other key clamps", key: "x", cursor: 9, count: 3, page: 0, wants: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.wants, Moved(tt.cursor, tt.count, tt.page, tt.key))
		})
	}
}

// TestMoves covers the keys that move a list cursor and a key that does not.
func TestMoves(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"j", "k", "down", "up", "g", "G", "home", "end", "pgdown", "pgup"} {
		assert.True(t, Moves(key), key)
	}

	assert.False(t, Moves("x"))
	assert.False(t, Moves("enter"))
}

// storedWindow returns a window of 100 rows per page with its first pages stored in order.
//
// Parameters:
//   - total: the total each page reports, or [catalog.TotalUnknown].
//   - rows: how many rows each stored page has.
//
// Returns:
//   - *catalog.Window[int]: the window, with nothing in flight.
func storedWindow(total int, rows ...int) *catalog.Window[int] {
	win := catalog.NewWindow[int](catalog.DefaultPageSize)

	// With no rows to show, Missing at a page's first row asks for that page alone once the pages
	// before it are stored.
	for index, n := range rows {
		win.Missing(index*catalog.DefaultPageSize, 0)
		win.Store(index, catalog.Page[int]{Items: make([]int, n), Total: total})
	}

	return win
}

// TestCountText covers the count of a listing:
//   - empty while nothing has loaded.
//   - the total once it is known.
//   - the rows loaded so far with a plus while more may follow.
func TestCountText(t *testing.T) {
	t.Parallel()

	// tests lists a window with the count it should show.
	tests := []struct {
		win  *catalog.Window[int]
		name string
		want string
	}{
		{name: "nothing loaded", win: storedWindow(catalog.TotalUnknown), want: ""},
		{name: "known total", win: storedWindow(1046, 100), want: "1,046"},
		{name: "unknown total", win: storedWindow(catalog.TotalUnknown, 100, 100, 100, 100, 100), want: "500+"},
		{name: "empty listing", win: storedWindow(0, 0), want: "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, CountText(tt.win))
		})
	}
}

// TestRangeText covers the range of the visible rows:
//   - from the first to the last.
//   - stopping at the last row known.
//   - nothing for an empty list.
func TestRangeText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1–13 of 1,046", RangeText(0, 13, 1046, "1,046"))
	assert.Equal(t, "1,040–1,046 of 1,046", RangeText(1039, 13, 1046, "1,046"), "the range stops at the last row")
	assert.Equal(t, "489–500 of 500+", RangeText(488, 13, 500, "500+"), "rows not loaded yet are left out")
	assert.Empty(t, RangeText(0, 13, 0, ""), "an empty list has no range")
}

// TestPositionScrollTo covers the window a scrollbar scrolls to. The cursor stays on its row, even
// out of view, and the window is free of it. The window stays within the rows, and a panel that
// shows no rows keeps the position as it is.
func TestPositionScrollTo(t *testing.T) {
	t.Parallel()

	pos := Position{Cursor: 12, Offset: 10, Free: false}

	pos.ScrollTo(30, 5, 100)
	assert.Equal(t, Position{Cursor: 12, Offset: 30, Free: true}, pos)

	pos.ScrollTo(99, 5, 100)
	assert.Equal(t, Position{Cursor: 12, Offset: 95, Free: true}, pos, "the last window")

	pos.ScrollTo(-4, 5, 100)
	assert.Equal(t, Position{Cursor: 12, Offset: 0, Free: true}, pos)

	pos.ScrollTo(50, 0, 100)
	assert.Equal(t, Position{Cursor: 12, Offset: 0, Free: true}, pos, "no rows show")
}

// TestPositionFree covers a window a scrollbar or the wheel moved away from the cursor:
//   - it shows the rows it moved to, kept within the rows there are, and a resize keeps it there.
//   - the wheel scrolls it 3 rows a step.
//   - a key's move of the cursor brings the cursor back into view.
//   - a click picks a row of the window as it shows.
func TestPositionFree(t *testing.T) {
	t.Parallel()

	pos := Position{Cursor: 2, Offset: 0, Free: false}
	pos.ScrollTo(50, 10, 100)
	assert.Equal(t, 50, pos.Shown(10, 100), "the cursor stays out of view")
	assert.Equal(t, 40, pos.Shown(10, 50), "the window stays within the rows")

	pos.Fit(20, 60)
	assert.Equal(t, Position{Cursor: 2, Offset: 40, Free: true}, pos, "a resize keeps the window")

	pos.Wheel(keymap.Down, 20, 60)
	assert.Equal(t, Position{Cursor: 2, Offset: 40, Free: true}, pos, "the last window")

	pos.Wheel(keymap.Up, 20, 60)
	assert.Equal(t, Position{Cursor: 2, Offset: 37, Free: true}, pos, "3 rows up")

	pos.Cursor = 3
	pos.Show(20, 60)
	assert.Equal(t, Position{Cursor: 3, Offset: 3, Free: false}, pos, "the cursor shows again")

	pos.ScrollTo(30, 20, 60)
	pos.Point(35, 20, 60)
	assert.Equal(t, Position{Cursor: 35, Offset: 30, Free: false}, pos, "the window stays where it shows")

	fixed := Position{Cursor: 30, Offset: 0, Free: false}
	assert.Equal(t, 21, fixed.Shown(10, 100), "a window not moved away shows the cursor")
}

// TestWheelStep covers the rows a step of the wheel scrolls, which are 3 down, 3 up, and none for
// another key.
func TestWheelStep(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 3, WheelStep(keymap.Down))
	assert.Equal(t, -3, WheelStep(keymap.Up))
	assert.Zero(t, WheelStep(keymap.Left))
}
