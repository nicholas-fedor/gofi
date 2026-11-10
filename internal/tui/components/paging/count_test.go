// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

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

	for index, n := range rows {
		win.Request(index)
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
