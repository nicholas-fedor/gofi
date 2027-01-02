// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gappedPage returns one page of a listing whose source leaves entries out. Each row is its place in the
// source's own listing.
//
// Parameters:
//   - index: the index of the page.
//   - size: how many entries a page covers.
//   - length: how many entries the listing holds, with those left out.
//   - reported: the total the source reports, or [TotalUnknown].
//   - hidden: the places of the entries left out.
//
// Returns:
//   - Page[int]: the page.
func gappedPage(index, size, length, reported int, hidden []int) Page[int] {
	page := Page[int]{Items: nil, Total: reported, Skipped: 0}

	for place := index * size; place < min((index+1)*size, length); place++ {
		if slices.Contains(hidden, place) {
			page.Skipped++

			continue
		}

		page.Items = append(page.Items, place)
	}

	return page
}

// TestWindowGaps covers a listing of 10 entries, 3 to a page, whose source leaves some out. Once every
// page has loaded, in any order, the rows are the entries left, without a gap between them. A row looked
// up by its entry has the index it shows at. That holds with a reported total and without one.
//
// Every row a list kept by its index before a page loaded is still on its entry afterwards.
func TestWindowGaps(t *testing.T) {
	t.Parallel()

	const size, length = 3, 10

	// tests lists the entries left out.
	tests := []struct {
		// name names the case.
		name string
		// hidden are the places of the entries left out.
		hidden []int
	}{
		{name: "none", hidden: nil},
		{name: "one on the first page", hidden: []int{1}},
		{name: "one on every page", hidden: []int{0, 4, 8, 9}},
		{name: "a whole page", hidden: []int{3, 4, 5}},
		{name: "a whole first page", hidden: []int{0, 1, 2}},
		{name: "every entry", hidden: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
	}

	for _, tt := range tests {
		for _, order := range [][]int{{0, 1, 2, 3}, {3, 2, 1, 0}, {2, 0, 3, 1}} {
			for _, reported := range []int{length, TotalUnknown} {
				t.Run(fmt.Sprintf("%s, pages %v, total %d", tt.name, order, reported), func(t *testing.T) {
					t.Parallel()

					win := NewWindow[int](size)
					for _, index := range order {
						checkedDeliver(t, win, index, gappedPage(index, size, length, reported, tt.hidden))
					}

					checkRows(t, win, slices.DeleteFunc([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, func(place int) bool {
						return slices.Contains(tt.hidden, place)
					}))
				})
			}
		}
	}
}

// checkedDeliver stores a page in a window and checks that each row loaded before is where the returned
// shift says.
//
// Parameters:
//   - t: the test.
//   - win: the window.
//   - index: the index of the page.
//   - page: the page.
func checkedDeliver(t *testing.T, win *Window[int], index int, page Page[int]) {
	t.Helper()

	before := rowsOf(win)
	shift := deliver(win, index, page)

	for row, entry := range before {
		got, ok := win.Row(shift.Row(row))
		require.True(t, ok)
		assert.Equal(t, entry, got, "row %d after page %d", row, index)
	}
}

// checkRows checks that the rows of a window with every page loaded match a list of entries. Each entry is
// found at its own index and on the page the source listed it on.
//
// Parameters:
//   - t: the test.
//   - win: the window.
//   - want: the entries, each its place in the source's listing.
func checkRows(t *testing.T, win *Window[int], want []int) {
	t.Helper()

	count, more := win.Length()
	assert.Equal(t, len(want), count)
	assert.False(t, more)
	assert.Len(t, rowsOf(win), len(want))

	for row, entry := range want {
		got, ok := win.Row(row)
		require.True(t, ok, "row %d", row)
		assert.Equal(t, entry, got)

		found, ok := win.Find(func(other *int) bool { return *other == entry })
		require.True(t, ok)
		assert.Equal(t, row, found)
		assert.Equal(t, entry/win.Size(), win.PageOf(row))
	}
}

// rowsOf returns the loaded rows among the first 20 of a window by their index.
//
// Parameters:
//   - win: the window.
//
// Returns:
//   - map[int]int: the rows.
func rowsOf(win *Window[int]) map[int]int {
	rows := map[int]int{}

	for i := range 20 {
		if row, ok := win.Row(i); ok {
			rows[i] = row
		}
	}

	return rows
}

// TestWindowGapsMissing covers a page with one track left out. The listing goes on after it, and the
// pages that follow are still asked for by their own index.
func TestWindowGapsMissing(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](DefaultPageSize)
	deliver(win, 0, gappedPage(0, DefaultPageSize, 300, 300, []int{40}))

	length, more := win.Length()
	assert.Equal(t, 299, length)
	assert.False(t, more)

	assert.Empty(t, win.Missing(18, testVisible), "row 98 is the last of the first page")
	assert.Equal(t, []int{1}, win.Missing(19, testVisible), "row 99 is on the second page")
}

// TestWindowGapsKept covers a page with entries left out that is dropped and loaded again. The length
// and the later rows stay while it is gone. When it comes back with another count of entries left out, the
// later rows move by the difference. A reset forgets the gaps.
func TestWindowGapsKept(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](3)
	for index := range 3 {
		deliver(win, index, gappedPage(index, 3, 9, 9, []int{0, 1}))
	}

	win.Trim(func(index int) bool { return index != 0 })

	length, _ := win.Length()
	assert.Equal(t, 7, length)

	row, ok := win.Row(1)
	require.True(t, ok)
	assert.Equal(t, 3, row)

	for _, tt := range []struct {
		// hidden are the places of the entries left out now.
		hidden []int
		// want is the index of entry 3.
		want int
	}{{hidden: []int{0}, want: 2}, {hidden: []int{0}, want: 2}, {hidden: nil, want: 3}, {hidden: []int{0, 1, 2}, want: 0}} {
		at, found := win.Find(func(row *int) bool { return *row == 3 })
		require.True(t, found)

		shift := deliver(win, 0, gappedPage(0, 3, 9, 9, tt.hidden))
		assert.Equal(t, tt.want, shift.Row(at))

		row, ok = win.Row(tt.want)
		require.True(t, ok)
		assert.Equal(t, 3, row)
	}

	win.Reset()
	assert.Empty(t, win.gaps)
}

// TestWindowGapsPastEnd covers a listing that turns out to end before a page with entries left out, such as
// after the library shrank. The page past the end takes nothing from the length.
func TestWindowGapsPastEnd(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](3)
	deliver(win, 2, gappedPage(2, 3, 9, 9, []int{7}))
	deliver(win, 1, gappedPage(1, 3, 4, 4, nil))

	length, more := win.Length()
	assert.Equal(t, 4, length)
	assert.False(t, more)
}

// TestShiftGone covers rows that are loading when their page leaves one entry out. Only the last of them has
// no row, whether the page is full or ends the listing.
func TestShiftGone(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// length is how many entries the listing holds.
		length int
		// want is the row that is gone.
		want int
	}{{name: "full page", length: 20, want: 9}, {name: "short page", length: 4, want: 3}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			shift := deliver(NewWindow[int](10), 0, gappedPage(0, 10, tt.length, TotalUnknown, []int{1}))

			for row := range 10 {
				assert.Equal(t, row == tt.want, shift.Gone(row), "row %d", row)
			}
		})
	}
}

// TestShiftShortReload covers a page with entries left out that loads again as the listing's last page, with
// fewer entries. The rows of the page before it and the entries still on the page do not move.
func TestShiftShortReload(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](10)
	deliver(win, 0, gappedPage(0, 10, 30, TotalUnknown, nil))
	deliver(win, 1, gappedPage(1, 10, 30, TotalUnknown, []int{15, 16, 17, 18, 19}))

	shift := deliver(win, 1, gappedPage(1, 10, 13, TotalUnknown, nil))

	for row := range 13 {
		assert.Equal(t, row, shift.Row(row))
		assert.False(t, shift.Gone(row), "row %d", row)
	}
}

// TestWindowGapsShrunk covers a listing that turns out to end on a page that left out more entries than
// the listing still has there. The rows of the page before it all count. The length is 0 when that page has none either.
func TestWindowGapsShrunk(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// hidden are the places left out of the first page.
		hidden []int
		// want is the length.
		want int
	}{{hidden: nil, want: 3}, {hidden: []int{0, 1, 2}, want: 0}} {
		win := NewWindow[int](3)
		deliver(win, 1, gappedPage(1, 3, 9, 9, []int{3, 4, 5}))
		deliver(win, 0, gappedPage(0, 3, 4, 4, tt.hidden))

		length, more := win.Length()
		assert.Equal(t, tt.want, length)
		assert.False(t, more)
	}
}
