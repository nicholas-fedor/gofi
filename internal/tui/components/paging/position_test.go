// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestPositionPoint covers moving a cursor to a clicked row: the rows that show stay where they are,
// and a row out of view scrolls into it.
func TestPositionPoint(t *testing.T) {
	t.Parallel()

	pos := Position{Cursor: 12, Offset: 0}
	pos.Point(5, 10, 30)
	assert.Equal(t, Position{Cursor: 5, Offset: 3}, pos, "the rows the cursor kept in view stay")

	pos.Point(20, 10, 30)
	assert.Equal(t, Position{Cursor: 20, Offset: 11}, pos)

	pos.Point(20, 25, 30)
	assert.Equal(t, Position{Cursor: 20, Offset: 5}, pos, "no blank rows show below the last row")
}

// TestScrolled covers the first visible row. It keeps the cursor in view. It never leaves blank
// rows below the last row while the rows fill the view, as after the view grew.
func TestScrolled(t *testing.T) {
	t.Parallel()

	// tests lists each scroll position with the first row it gives.
	tests := []struct {
		// name names the case.
		name string
		// offset, cursor, visible and count are the arguments.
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

// storedWindow returns a window of 100 rows per page with its first pages landed in order.
//
// Parameters:
//   - total: the total each page reports, or [catalog.TotalUnknown].
//   - rows: how many rows each landed page holds.
//
// Returns:
//   - *catalog.Window[int]: the window, with nothing in flight.
func storedWindow(total int, rows ...int) *catalog.Window[int] {
	win := catalog.NewWindow[int](catalog.DefaultPageSize)

	// With no rows to show, Missing at a page's first row asks for that page alone once the pages
	// before it have landed.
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

// TestPositionScrollTo covers the window a scrollbar asks for. The cursor moves with it and keeps
// its row on the screen. The window stays within the rows, and a panel that shows no rows keeps
// the position as it is.
func TestPositionScrollTo(t *testing.T) {
	t.Parallel()

	pos := Position{Cursor: 12, Offset: 10}

	pos.ScrollTo(30, 5, 100)
	assert.Equal(t, Position{Cursor: 32, Offset: 30}, pos)

	pos.ScrollTo(99, 5, 100)
	assert.Equal(t, Position{Cursor: 97, Offset: 95}, pos, "the last window")

	pos.ScrollTo(-4, 5, 100)
	assert.Equal(t, Position{Cursor: 2, Offset: 0}, pos)

	pos.ScrollTo(50, 0, 100)
	assert.Equal(t, Position{Cursor: 2, Offset: 0}, pos, "no rows show")

	off := Position{Cursor: 40, Offset: 0}
	off.ScrollTo(10, 5, 100)
	assert.Equal(t, Position{Cursor: 14, Offset: 10}, off, "a cursor out of view lands on the window's last row")
}
