// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testVisible is how many rows the lists in these tests show, so Missing covers 80 rows on each
// side of the cursor.
const testVisible = 30

// errWindowLoad stands in for a source that cannot be reached.
var errWindowLoad = errors.New("connection refused")

// sourcePage returns one page of a listing as a source with pages of DefaultPageSize rows
// returns it. Each row holds its own index, so a lookup shows where its value came from.
//
// Parameters:
//   - index: the index of the page.
//   - length: how many rows the listing holds.
//   - reported: the total the source reports, or [TotalUnknown].
//
// Returns:
//   - Page[int]: the page.
func sourcePage(index, length, reported int) Page[int] {
	first := index * DefaultPageSize

	items := make([]int, max(min(DefaultPageSize, length-first), 0))
	for i := range items {
		items[i] = first + i
	}

	return Page[int]{Items: items, Total: reported}
}

// deliver lands a page in win as a fetch that Missing asked for would.
//
// Parameters:
//   - win: the window.
//   - index: the index of the page.
//   - page: the page the source returned.
func deliver[T any](win *Window[T], index int, page Page[T]) {
	win.loading[index] = struct{}{}
	win.Store(index, page)
}

// loadedWindow returns a window of DefaultPageSize rows per page with pages of a listing landed
// in the order given.
//
// Parameters:
//   - length: how many rows the listing holds.
//   - reported: the total the source reports, or [TotalUnknown].
//   - loaded: the indexes of the pages to land, in order.
//
// Returns:
//   - *Window[int]: the window, with nothing in flight.
func loadedWindow(length, reported int, loaded ...int) *Window[int] {
	win := NewWindow[int](DefaultPageSize)
	for _, index := range loaded {
		deliver(win, index, sourcePage(index, length, reported))
	}

	return win
}

// TestNewWindow covers a new window starting empty with an unknown total, and a size below 1
// selecting the default page size.
func TestNewWindow(t *testing.T) {
	t.Parallel()

	// tests pair the size a window is built with and the page size it uses.
	tests := []struct {
		name string
		size int
		want int
	}{
		{name: "given size", size: 25, want: 25},
		{name: "zero selects the default", size: 0, want: DefaultPageSize},
		{name: "negative selects the default", size: -1, want: DefaultPageSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			win := NewWindow[int](tt.size)
			assert.Equal(t, tt.want, win.Size())
			require.NoError(t, win.Err())

			rows, more := win.Length()
			assert.Zero(t, rows)
			assert.True(t, more, "an unknown total may have rows to come")

			assert.Equal(t, TotalUnknown, win.total)
		})
	}
}

// TestWindowMissing covers the pages Missing asks for at the start, the middle and the end of a
// listing. It asks for the visible rows plus 50 more on each side of the cursor, up to the last
// row once the total is known. It leaves out the pages loaded or in flight, and asks for the page
// of the cursor first, then the nearest. It keeps at most 2 pages in flight. The pages it asks for
// go in flight.
func TestWindowMissing(t *testing.T) {
	t.Parallel()

	unknown := TotalUnknown

	// tests describe a window over a listing, the pages in flight from it, the cursor, and the pages
	// Missing asks for. Each window has its own listing, so the subtests share nothing.
	tests := []struct {
		win    *Window[int]
		name   string
		flying []int
		want   []int
		cursor int
	}{
		{win: loadedWindow(1000, unknown), name: "start", flying: nil, want: []int{0}, cursor: 0},
		{win: loadedWindow(1000, unknown), name: "start reaching page 1", flying: nil, want: []int{0, 1}, cursor: 30},
		{win: loadedWindow(1000, unknown), name: "page 0 in flight", flying: []int{0}, want: nil, cursor: 0},
		{win: loadedWindow(1000, unknown), name: "page 0 in flight, 1 reached", flying: []int{0}, want: []int{1}, cursor: 30},
		{win: loadedWindow(1000, unknown, 0), name: "past the loaded rows", flying: nil, want: []int{1}, cursor: 99},
		{win: loadedWindow(1000, 1000, 0), name: "middle", flying: nil, want: []int{5, 4}, cursor: 500},
		{win: loadedWindow(1000, 1000, 0, 4), name: "middle, page 4 loaded", flying: nil, want: []int{5}, cursor: 500},
		{win: loadedWindow(1000, 1000, 0), name: "middle, page 5 in flight", flying: []int{5}, want: []int{4}, cursor: 500},
		{win: loadedWindow(1000, 1000, 0), name: "end", flying: nil, want: []int{9}, cursor: 999},
		{win: loadedWindow(1000, 1000, 0), name: "two pages in flight", flying: []int{1, 2}, want: nil, cursor: 500},
		{win: loadedWindow(1000, 1000, 0), name: "one page in flight elsewhere", flying: []int{1}, want: []int{5}, cursor: 500},
		{win: loadedWindow(1000, 1000, 0), name: "end spanning two pages", flying: nil, want: []int{9, 8}, cursor: 950},
		{win: loadedWindow(250, unknown, 0, 2), name: "end of a short listing", flying: nil, want: []int{1}, cursor: 249},
		{win: loadedWindow(0, unknown, 0), name: "empty listing", flying: nil, want: nil, cursor: 0},
		{win: loadedWindow(1000, unknown), name: "cursor before the start", flying: nil, want: nil, cursor: -200},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for _, index := range tt.flying {
				tt.win.loading[index] = struct{}{}
			}

			assert.Equal(t, tt.want, tt.win.Missing(tt.cursor, testVisible))
			assert.Len(t, tt.win.loading, len(tt.flying)+len(tt.want))

			for _, index := range tt.want {
				assert.Contains(t, tt.win.loading, index)
			}
		})
	}
}

// TestWindowStore covers how landed pages settle the length:
//   - an unknown total while full pages land.
//   - a short or empty page ending the listing.
//   - a reported total.
//   - the smallest total holding when a short page undercuts the reported total or an empty page
//     lands out of order.
func TestWindowStore(t *testing.T) {
	t.Parallel()

	unknown := TotalUnknown

	// tests describe a listing, the pages that land from it in order, and the length they leave.
	tests := []struct {
		name     string
		loaded   []int
		length   int
		reported int
		want     int
		more     bool
	}{
		{name: "full page with an unknown total", loaded: []int{0}, length: 1000, reported: unknown, want: 100, more: true},
		{name: "full pages, unknown total", loaded: []int{0, 1}, length: 1000, reported: unknown, want: 200, more: true},
		{name: "short page ends the listing", loaded: []int{0, 1}, length: 150, reported: unknown, want: 150, more: false},
		{name: "empty last page", loaded: []int{0, 1, 2}, length: 200, reported: unknown, want: 200, more: false},
		{name: "reported total", loaded: []int{0}, length: 1000, reported: 1000, want: 1000, more: false},
		{name: "short page under a reported total", loaded: []int{0, 9}, length: 995, reported: 1000, want: 995, more: false},
		{name: "empty page lands first", loaded: []int{0, 2, 1}, length: 150, reported: unknown, want: 150, more: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			win := loadedWindow(tt.length, tt.reported, tt.loaded...)

			length, more := win.Length()
			assert.Equal(t, tt.want, length)
			assert.Equal(t, tt.more, more)
			assert.Empty(t, win.loading, "every page that landed is out of flight")
		})
	}
}

// TestWindowStoreRows covers the rows a window keeps of a page. It keeps its own copy, so a
// source that reuses its slice does not change the rows shown. It never keeps more than a page
// of them.
func TestWindowStoreRows(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](DefaultPageSize)
	page := sourcePage(0, 1000, TotalUnknown)
	page.Items = append(page.Items, DefaultPageSize)
	deliver(win, 0, page)

	page.Items[0] = -1

	got, ok := win.Row(0)
	require.True(t, ok)
	assert.Zero(t, got, "the window keeps its own copy")

	length, more := win.Length()
	assert.Equal(t, DefaultPageSize, length, "the row past the page is dropped")
	assert.True(t, more)
}

// TestWindowIgnoresStrays covers Store and Fail ignoring pages that Missing has not asked for,
// such as the late arrivals of a listing a reset dropped.
func TestWindowIgnoresStrays(t *testing.T) {
	t.Parallel()

	// tests are the ways a stray page can land.
	tests := []struct {
		land func(win *Window[int])
		name string
	}{
		{land: func(win *Window[int]) { win.Store(0, sourcePage(0, 1000, 1000)) }, name: "page"},
		{land: func(win *Window[int]) { win.Fail(0, errWindowLoad) }, name: "failure"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			win := NewWindow[int](DefaultPageSize)
			require.Equal(t, []int{0}, win.Missing(0, testVisible))

			win.Reset()
			tt.land(win)
			require.NoError(t, win.Err())

			length, more := win.Length()
			assert.Zero(t, length)
			assert.True(t, more)
			assert.Equal(t, []int{0}, win.Missing(0, testVisible), "the page is asked for again")
		})
	}
}

// TestWindowFailure covers an error then a retry. A failed page records the error and leaves
// flight. Missing then asks for nothing until a reset, so an offline source is not asked again
// on every arrival or key press. A page already in flight still lands without clearing the
// error, and the retry after the reset loads the failed page.
func TestWindowFailure(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](DefaultPageSize)
	require.Equal(t, []int{0, 1}, win.Missing(30, testVisible))

	win.Fail(0, errWindowLoad)
	require.ErrorIs(t, win.Err(), errWindowLoad)
	assert.NotContains(t, win.loading, 0, "the failed page is out of flight")
	assert.Nil(t, win.Missing(30, testVisible), "the failed page is not asked for again")
	assert.Nil(t, win.Missing(500, testVisible), "nor is any other page")

	win.Store(1, sourcePage(1, 1000, TotalUnknown))
	require.ErrorIs(t, win.Err(), errWindowLoad, "a later page landing keeps the error")

	_, ok := win.Row(0)
	assert.False(t, ok, "the failed page is not loaded")

	got, ok := win.Row(100)
	require.True(t, ok, "the page in flight landed")
	assert.Equal(t, 100, got)

	win.Reset()
	require.Equal(t, []int{0, 1}, win.Missing(30, testVisible), "the retry asks for the pages again")
	win.Store(0, sourcePage(0, 1000, TotalUnknown))
	require.NoError(t, win.Err())

	got, ok = win.Row(0)
	require.True(t, ok)
	assert.Zero(t, got)
}

// TestWindowReset covers a reset dropping the loaded pages, the pages in flight, the total and
// the error. The reset keeps the page size, so the listing starts over.
func TestWindowReset(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](25)
	deliver(win, 0, Page[int]{Items: make([]int, 25), Total: 60})
	require.Equal(t, []int{1, 2}, win.Missing(0, testVisible), "the known total stops at page 2")
	win.Fail(1, errWindowLoad)

	win.Reset()

	assert.Equal(t, 25, win.Size())
	assert.Empty(t, win.pages)
	assert.Empty(t, win.loading)
	require.NoError(t, win.Err())

	length, more := win.Length()
	assert.Zero(t, length)
	assert.True(t, more)

	assert.Equal(t, TotalUnknown, win.total)

	assert.Equal(t, []int{0, 1}, win.Missing(0, testVisible), "the total is unknown again, two pages at a time")
}

// TestWindowNext covers the pages a background fill asks for. It asks nothing while the total is
// unknown or a page is in flight. It fills outwards from a row, the page after before the page
// before at each distance, until every page has loaded or the most pages it may load have. A
// failure stops it.
func TestWindowNext(t *testing.T) {
	t.Parallel()

	win := NewWindow[int](DefaultPageSize)

	_, ok := win.Next(0, math.MaxInt)
	assert.False(t, ok, "the total is unknown")

	require.Equal(t, []int{0}, win.Missing(0, testVisible))

	_, ok = win.Next(0, math.MaxInt)
	assert.False(t, ok, "a page is in flight")

	win.Store(0, sourcePage(0, 450, 450))

	var order []int

	for {
		index, more := win.Next(250, math.MaxInt)
		if !more {
			break
		}

		_, again := win.Next(250, math.MaxInt)
		assert.False(t, again, "one page at a time")

		order = append(order, index)
		win.Store(index, sourcePage(index, 450, 450))
	}

	assert.Equal(t, []int{2, 3, 1, 4}, order)

	capped := NewWindow[int](DefaultPageSize)
	capped.Missing(0, testVisible)
	capped.Store(0, sourcePage(0, 450, 450))

	index, ok := capped.Next(0, 2)
	require.True(t, ok)
	capped.Store(index, sourcePage(index, 450, 450))

	_, ok = capped.Next(0, 2)
	assert.False(t, ok, "two pages are the most this fill loads")

	failed := NewWindow[int](DefaultPageSize)
	failed.Missing(0, testVisible)
	failed.Store(0, sourcePage(0, 450, 450))

	index, next := failed.Next(0, math.MaxInt)
	require.True(t, next)
	failed.Fail(index, errWindowLoad)

	_, ok = failed.Next(0, math.MaxInt)
	assert.False(t, ok, "a failure stops the fill")
}

// TestWindowRow covers row lookups. Rows on loaded pages are found, including a short last page.
// The rows before the start, on a page not loaded yet and past the end are not loaded.
func TestWindowRow(t *testing.T) {
	t.Parallel()

	win := loadedWindow(950, 950, 0, 2, 9)

	// tests are the rows looked up, and what each lookup returns.
	tests := []struct {
		name string
		row  int
		want int
		ok   bool
	}{
		{name: "first row", row: 0, want: 0, ok: true},
		{name: "last row of a page", row: 99, want: 99, ok: true},
		{name: "page not loaded", row: 100, want: 0, ok: false},
		{name: "later loaded page", row: 250, want: 250, ok: true},
		{name: "last row", row: 949, want: 949, ok: true},
		{name: "past the end of the short last page", row: 950, want: 0, ok: false},
		{name: "page past the end", row: 1000, want: 0, ok: false},
		{name: "before the start", row: -1, want: 0, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := win.Row(tt.row)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestWindowFind covers finding a loaded row by its index, and a window idle until a page is asked for.
func TestWindowFind(t *testing.T) {
	t.Parallel()

	win := loadedWindow(950, 950, 2, 0)

	index, ok := win.Find(func(row *int) bool { return *row == 250 })
	assert.True(t, ok)
	assert.Equal(t, 250, index)

	_, ok = win.Find(func(row *int) bool { return *row == 150 })
	assert.False(t, ok, "page 1 is not loaded")
	assert.True(t, win.Idle())

	require.NotEmpty(t, win.Missing(150, testVisible))
	assert.False(t, win.Idle())
}

// TestWindowBound covers the rows a list scrolls through: no bound while more rows may follow,
// and the rows the listing holds once its total is known.
func TestWindowBound(t *testing.T) {
	t.Parallel()

	assert.Equal(t, math.MaxInt, loadedWindow(1000, TotalUnknown, 0).Bound(), "more rows may follow")
	assert.Equal(t, 150, loadedWindow(150, TotalUnknown, 0, 1).Bound(), "a short page ends the listing")
	assert.Equal(t, 1000, loadedWindow(1000, 1000, 0).Bound(), "the source reports the total")
}

// TestWindowAll covers every loaded row coming out once, whatever order the pages landed in.
func TestWindowAll(t *testing.T) {
	t.Parallel()

	rows := slices.Sorted(loadedWindow(1000, TotalUnknown, 2, 0).All())

	require.Len(t, rows, 2*DefaultPageSize)
	assert.Equal(t, 0, rows[0])
	assert.Equal(t, DefaultPageSize-1, rows[DefaultPageSize-1])
	assert.Equal(t, 2*DefaultPageSize, rows[DefaultPageSize])
	assert.Equal(t, 3*DefaultPageSize-1, rows[len(rows)-1])
}
