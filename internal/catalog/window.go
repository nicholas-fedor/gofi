// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"cmp"
	"iter"
	"maps"
	"math"
	"slices"
)

// Window holds a listing a frontend loads lazily, one page at a time, such as the albums of a
// source.
//
// It is pure data. The caller fetches the pages Missing and Next name and reports each one back
// through Store or Fail. It drops the arrivals of an older generation itself. Pages go in flight
// only through Missing and Next, and Store and Fail drop any other arrival.
type Window[T any] struct {
	// pages holds the loaded pages by index. Page i holds the rows from i*size up to i*size+size.
	pages map[int][]T
	// loading holds the indexes of the pages requested but neither stored nor failed yet.
	loading map[int]struct{}
	// err is the last failure to load a page since the last reset, or nil. While it is set,
	// Missing requests nothing.
	err error
	// size is how many rows a page holds.
	size int
	// total is how many rows the listing holds, or [TotalUnknown] until a page reports
	// it or a short page ends the listing.
	total int
}

// Paging is how a source's listings load page by page. Its zero value pages by
// [DefaultPageSize] rows and loads only the rows around what shows.
type Paging struct {
	// Rows is how many rows a page holds, or 0 for [DefaultPageSize].
	Rows int
	// Fill reports whether a frontend loads the rest of a listing in the background once its total
	// is known, for a source whose every request costs a round trip.
	Fill bool
	// Local reports whether the source answers a page from this computer, at once. A frontend then
	// loads the rows a dragged scrollbar passes as it moves, rather than once its thumb rests.
	Local bool
}

// Paging of a window.
const (
	// DefaultPageSize is how many rows a page holds unless the window is given another size.
	DefaultPageSize = 100
	// prefetchRows is how many rows beyond the visible ones Missing covers on each side of the
	// cursor, so scrolling rarely reaches a row that is still loading.
	prefetchRows = 50
	// inFlight is the most pages Missing has in flight at once. A fast scroll then asks for few
	// pages of the rows it passes, and each page that lands makes room for the rows in view.
	inFlight = 2
)

// PageRows returns how many rows a page holds: Rows, or [DefaultPageSize] when Rows is 0.
//
// Returns:
//   - int: the rows.
func (p Paging) PageRows() int {
	return cmp.Or(p.Rows, DefaultPageSize)
}

// NewWindow returns an empty window whose total is unknown.
//
// Parameters:
//   - size: how many rows a page holds. A size below 1 selects DefaultPageSize.
//
// Returns:
//   - *Window[T]: the window.
func NewWindow[T any](size int) *Window[T] {
	if size < 1 {
		size = DefaultPageSize
	}

	return &Window[T]{
		pages:   map[int][]T{},
		loading: map[int]struct{}{},
		err:     nil,
		size:    size,
		total:   TotalUnknown,
	}
}

// Missing returns the pages to fetch so the rows around the cursor are loaded, and marks them
// in flight.
//
// The rows it covers are the visible rows plus 50 more on each side of the cursor, up to the
// last row once the total is known. Pages that are loaded or in flight are left out. At most 2
// pages are in flight at once, the nearest the cursor first, so the caller asks again as each
// lands. After a failure it returns nothing until a reset, so an unreachable source is not asked
// again on every key press.
//
// Parameters:
//   - cursor: the row under the cursor.
//   - visible: how many rows the list shows at once.
//
// Returns:
//   - []int: the indexes of the pages to fetch, the nearest the cursor first and the one after the
//     cursor before the one before it at the same distance, or nil when none are missing or 2 are
//     in flight already.
func (w *Window[T]) Missing(cursor, visible int) []int {
	if w.err != nil {
		return nil
	}

	reach := max(visible, 0) + prefetchRows
	first, last := max(cursor-reach, 0), cursor+reach

	if w.total != TotalUnknown {
		last = min(last, w.total-1)
	}

	if first > last {
		return nil
	}

	return w.nearest(min(max(cursor, first), last)/w.size, first/w.size, last/w.size)
}

// nearest marks in flight, and returns, the pages from low to high that are neither loaded nor in
// flight, the nearest a page first, until 2 pages are in flight. At the same distance, the page
// after comes before the page before.
//
// Parameters:
//   - at: the page to start from.
//   - low: the first page to ask for.
//   - high: the last page to ask for.
//
// Returns:
//   - []int: the pages, or nil for none.
func (w *Window[T]) nearest(at, low, high int) []int {
	var pages []int

	for distance := 0; len(w.loading) < inFlight && (at+distance <= high || at-distance >= low); distance++ {
		for _, index := range [2]int{at + distance, at - distance} {
			_, loaded := w.pages[index]
			_, asked := w.loading[index]

			if index < low || index > high || loaded || asked || len(w.loading) >= inFlight {
				continue
			}

			w.loading[index] = struct{}{}
			pages = append(pages, index)
		}
	}

	return pages
}

// Store records the arrival of a page that Missing asked for.
//
// It keeps a copy of at most size rows of the page. The total becomes the smallest of the
// totals the pages report and the ends they imply: a page shorter than the page size ends the
// listing at its last row. Taking the smallest keeps an empty page that lands early from
// moving the end past a short page before it. A page that is not in flight, such as one
// requested before a reset, is ignored.
//
// Parameters:
//   - index: the index of the page.
//   - page: the page the source returned.
func (w *Window[T]) Store(index int, page Page[T]) {
	if !w.land(index) {
		return
	}

	rows := slices.Clone(page.Items[:min(len(page.Items), w.size)])

	w.pages[index] = rows

	if page.Total >= 0 {
		w.limit(page.Total)
	}

	if len(rows) < w.size {
		w.limit(index*w.size + len(rows))
	}
}

// Fail records that a page Missing asked for could not be loaded. The page leaves flight, and
// the error stops Missing from requesting more until a reset. A failure for a page
// that is not in flight, such as one requested before a reset, is ignored.
//
// Parameters:
//   - index: the index of the page.
//   - err: why the page could not be loaded.
func (w *Window[T]) Fail(index int, err error) {
	if !w.land(index) {
		return
	}

	w.err = err
}

// Find returns the first loaded row that match reports, by its index in the listing.
//
// Parameters:
//   - match: reports whether a row is the one looked for.
//
// Returns:
//   - int: the row's index, or 0 when no loaded row matches.
//   - bool: whether a loaded row matches.
func (w *Window[T]) Find(match func(row *T) bool) (int, bool) {
	for _, index := range slices.Sorted(maps.Keys(w.pages)) {
		rows := w.pages[index]

		for i := range rows {
			if match(&rows[i]) {
				return index*w.size + i, true
			}
		}
	}

	return 0, false
}

// Idle reports whether no page is in flight.
//
// Returns:
//   - bool: whether every page asked for has landed or failed.
func (w *Window[T]) Idle() bool {
	return len(w.loading) == 0
}

// Next returns the page nearest to a row that has not loaded, and marks it in flight. A frontend
// that fills the listing in the background asks for it after each page lands.
//
// It names a page only while no page is in flight, so the fill asks for one page at a time and
// waits while the pages Missing named load. It names none while the total is unknown, after a
// failure, once most pages have loaded, or once every page has.
//
// Parameters:
//   - row: the row to fill outwards from, such as the first visible row.
//   - most: the most pages the window loads this way.
//
// Returns:
//   - int: the index of the page to fetch.
//   - bool: whether a page is to be fetched.
func (w *Window[T]) Next(row, most int) (int, bool) {
	if w.err != nil || w.total == TotalUnknown || len(w.loading) > 0 || len(w.pages) >= most {
		return 0, false
	}

	count := (w.total + w.size - 1) / w.size
	at := min(max(row, 0)/w.size, count-1)

	// The pages after the row come first at each distance, as a list is read downwards.
	for distance := range count {
		for _, index := range [2]int{at + distance, at - distance} {
			if index < 0 || index >= count {
				continue
			}

			if _, loaded := w.pages[index]; !loaded {
				w.loading[index] = struct{}{}

				return index, true
			}
		}
	}

	return 0, false
}

// Row returns one row of the listing.
//
// Parameters:
//   - i: the index of the row.
//
// Returns:
//   - T: the row, or the zero value when it is not loaded.
//   - bool: whether the row is loaded. Rows before the start, past the end, or on a page not
//     loaded yet are not.
//
//nolint:ireturn // T is the row type the caller names, not an interface.
func (w *Window[T]) Row(i int) (T, bool) {
	var zero T

	if i < 0 {
		return zero, false
	}

	rows, ok := w.pages[i/w.size]
	if !ok || i%w.size >= len(rows) {
		return zero, false
	}

	return rows[i%w.size], true
}

// All returns the rows that have loaded, page by page, in no particular order of the pages.
//
// Returns:
//   - [iter.Seq]: the rows.
func (w *Window[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, rows := range w.pages {
			for _, row := range rows {
				if !yield(row) {
					return
				}
			}
		}
	}
}

// Length returns how many rows the list holds, as far as the window knows.
//
// Returns:
//   - int: the total once it is known, or else the rows up to the end of the furthest loaded
//     page.
//   - bool: whether more rows may follow, which holds while the total is unknown.
func (w *Window[T]) Length() (int, bool) {
	if w.total != TotalUnknown {
		return w.total, false
	}

	extent := 0
	for index, rows := range w.pages {
		extent = max(extent, index*w.size+len(rows))
	}

	return extent, true
}

// Bound returns how many rows a list of the listing scrolls through. Once the total is known,
// that is the rows the listing holds. While more may follow there is no bound, since the rows
// past those that loaded show that they are loading or failed to.
//
// Returns:
//   - int: the rows, or [math.MaxInt] for no bound.
func (w *Window[T]) Bound() int {
	length, more := w.Length()
	if more {
		return math.MaxInt
	}

	return length
}

// Reset empties the window for a source switch or a refresh. It drops the loaded pages, the
// in-flight marks, the total and the error. It keeps the page size.
//
// Store and Fail ignore the late arrivals of pages that Missing has not asked for again. A page
// asked for again is in flight once more, so the caller must still drop arrivals from before
// the reset by their generation.
func (w *Window[T]) Reset() {
	clear(w.pages)
	clear(w.loading)

	w.err = nil
	w.total = TotalUnknown
}

// Err returns the last failure to load a page since the last reset.
//
// Returns:
//   - error: the failure, or nil when no page has failed.
func (w *Window[T]) Err() error {
	return w.err
}

// Size returns how many rows a page holds.
//
// Returns:
//   - int: the page size.
func (w *Window[T]) Size() int {
	return w.size
}

// land clears the in-flight mark of a page.
//
// Parameters:
//   - index: the index of the page.
//
// Returns:
//   - bool: whether the page was in flight.
func (w *Window[T]) land(index int) bool {
	_, ok := w.loading[index]
	delete(w.loading, index)

	return ok
}

// limit lowers the total to n, or sets it to n while it is unknown.
//
// Parameters:
//   - n: the row count a page reports or implies.
func (w *Window[T]) limit(n int) {
	if w.total == TotalUnknown || n < w.total {
		w.total = n
	}
}
