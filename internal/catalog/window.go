// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"iter"
	"maps"
	"math"
	"slices"
)

// Window holds a listing a frontend loads on demand, one page at a time, such as the albums of a
// source.
//
// Its rows follow each other without a gap where a source leaves entries out of a page. Its pages keep
// the offsets of the source.
//
// It is pure data. The caller fetches the pages Missing names and reports each one back through
// Store or Fail, which drop the arrivals of an older generation. Pages go in flight only through
// Missing, and Store and Fail drop any other arrival.
type Window[T any] struct {
	// err is the last failure to load a page since the last reset, or nil. Missing requests nothing
	// while it is set.
	err error
	// pages holds the loaded pages by index. Each page has the entries that start at its index times
	// the page size.
	pages map[int][]T
	// loading holds the indexes of the pages requested but neither stored nor failed yet.
	loading map[int]struct{}
	// gaps are the pages with entries left out, also once Trim dropped such a page.
	gaps gaps
	// size is how many rows a page holds.
	size int
	// total is how many entries the listing holds, with those left out, or [TotalUnknown] until a
	// page reports it or a short page ends the listing.
	total int
	// reached is the end of the furthest page that has loaded since the last reset, with the entries
	// left out. A listing of unknown length has no fewer, also once Trim dropped that page.
	reached int
}

// Paging of a window.
const (
	// DefaultPageSize is how many rows a page holds unless the window is given another size.
	DefaultPageSize = 100
	// prefetchRows is how many rows beyond the visible ones Missing covers on each side of the
	// cursor, so scrolling seldom reaches a row that is still loading.
	prefetchRows = 50
	// inFlight is the most pages Missing has in flight at once. A fast scroll then requests few
	// pages of the rows it passes, and each page that arrives makes room for the rows in view.
	inFlight = 2
)

// NewWindow returns an empty window whose total is unknown.
//
// Parameters:
//   - size: how many rows a page holds, or DefaultPageSize below 1.
//
// Returns:
//   - *Window[T]: the window.
func NewWindow[T any](size int) *Window[T] {
	if size < 1 {
		size = DefaultPageSize
	}

	return &Window[T]{
		pages:   map[int][]T{},
		gaps:    nil,
		loading: map[int]struct{}{},
		err:     nil,
		size:    size,
		total:   TotalUnknown,
		reached: 0,
	}
}

// Missing returns the pages to fetch so the rows around the cursor are loaded, and marks them in
// flight.
//
// The rows it covers are the visible rows plus 50 more on each side of the cursor, up to the last
// row once the total is known. Pages that are loaded or in flight are left out. At most 2 pages are
// in flight at once, the nearest the cursor first.
//
// The caller asks again as each one arrives. After a failure it returns nothing until a reset, so
// an unreachable source is not asked again on every key press.
//
// Parameters:
//   - cursor: the row under the cursor.
//   - visible: how many rows the list shows at once.
//
// Returns:
//   - []int: the indexes of the pages to fetch, the nearest the cursor first. At the same distance,
//     the one after the cursor comes before the one before it. It is nil when none are missing or 2
//     are in flight already.
func (w *Window[T]) Missing(cursor, visible int) []int {
	if w.err != nil {
		return nil
	}

	reach := max(visible, 0) + prefetchRows
	first, last := max(cursor-reach, 0), cursor+reach

	if length, more := w.Length(); !more {
		last = min(last, length-1)
	}

	if first > last {
		return nil
	}

	return w.nearest(w.PageOf(min(max(cursor, first), last)), w.PageOf(first), w.PageOf(last))
}

// nearest marks pages in flight and returns them.
//
// It takes the pages from low to high that are neither loaded nor in flight. It starts with the
// page nearest a page and stops at 2 pages in flight. At the same distance, the page after comes
// before the page before.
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
// It keeps a copy of at most size rows of the page.
//
// The total becomes the smallest of the totals the pages report and the ends they imply. A page that
// covers fewer entries than the page size, with those left out, ends the listing at its last row.
// Taking the smallest keeps an empty page that arrives first from moving the end past a short page
// before it. A page that is not in flight, such as one requested before a reset, is ignored.
//
// Parameters:
//   - index: the index of the page.
//   - page: the page the source returned.
//
// Returns:
//   - Shift: how the rows after the page moved, for a caller that keeps rows by their index.
func (w *Window[T]) Store(index int, page Page[T]) Shift {
	if !w.land(index) {
		return Shift{from: 0, by: 0}
	}

	rows := slices.Clone(page.Items[:min(len(page.Items), w.size)])

	covered := min(page.Covered(), w.size)

	w.pages[index] = rows

	end := index*w.size + covered

	w.reached = max(w.reached, end)

	if page.Total >= 0 {
		w.limit(page.Total)
	}

	if covered < w.size {
		w.limit(end)
	}

	return w.gaps.set(index, covered-len(rows), covered, w.size)
}

// Fail records that a page Missing asked for could not be loaded.
//
// The page leaves flight, and the error stops Missing from requesting more until a reset. A failure
// for a page that is not in flight, such as one requested before a reset, is ignored.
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
				return index*w.size - w.gaps.before(index) + i, true
			}
		}
	}

	return 0, false
}

// Idle reports whether no page is in flight.
//
// Returns:
//   - bool: whether every page asked for has arrived or failed.
func (w *Window[T]) Idle() bool {
	return len(w.loading) == 0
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

	page, place := w.gaps.locate(i, w.size)

	rows, ok := w.pages[page]
	if !ok || place >= len(rows) {
		return zero, false
	}

	return rows[place], true
}

// All returns the rows that have loaded, page by page, with the pages in any order.
//
// Returns:
//   - [iter.Seq][T]: the rows.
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

// Length returns how many rows the list holds, as far as the window knows. It leaves out the entries
// that the pages loaded so far leave out.
//
// Returns:
//   - int: the total once it is known, or else the rows up to the end of the furthest page that has
//     loaded.
//   - bool: whether more rows may follow, which holds while the total is unknown.
func (w *Window[T]) Length() (int, bool) {
	end, more := w.total, false
	if end == TotalUnknown {
		end, more = w.reached, true
	}

	return end - w.gaps.within(end, w.size), more
}

// PageOf returns the page a row is on.
//
// Parameters:
//   - i: the index of the row, at least 0.
//
// Returns:
//   - int: the index of the page.
func (w *Window[T]) PageOf(i int) int {
	page, _ := w.gaps.locate(i, w.size)

	return page
}

// Bound returns how many rows a list of the listing scrolls through.
//
// Once the total is known, that is how many rows the listing has. While more may follow there is no
// bound, since the rows past those that loaded show that they are loading or failed to.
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
// in-flight marks, the total, and the error, and keeps the page size.
//
// Store and Fail ignore the late arrivals of pages that Missing has not asked for again. A page
// asked for again is in flight once more, so the caller must still drop arrivals from before the
// reset by their generation.
func (w *Window[T]) Reset() {
	clear(w.pages)
	clear(w.loading)

	w.err, w.gaps = nil, nil
	w.total, w.reached = TotalUnknown, 0
}

// Loaded returns how many pages the window holds.
//
// Returns:
//   - int: the loaded pages.
func (w *Window[T]) Loaded() int {
	return len(w.pages)
}

// Trim drops the loaded pages its caller does not keep, so a listing scrolled from end to end has
// only the rows its frontend still shows or acts on. A dropped page loads again once Missing names
// it, and the listing's length stays as it is.
//
// Parameters:
//   - keep: reports whether the page with an index stays.
func (w *Window[T]) Trim(keep func(index int) bool) {
	for index := range w.pages {
		if !keep(index) {
			delete(w.pages, index)
		}
	}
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
