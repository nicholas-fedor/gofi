// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"cmp"
	"slices"
)

// Shift is how the rows of a [Window] moved when a page loaded. Its zero value moves none.
type Shift struct {
	// from is the first row that moved, by its index before the page loaded.
	from int
	// by is how far the rows moved, negative toward the start of the listing.
	by int
}

// gap is a page some of whose entries the source left out.
type gap struct {
	// page is the index of the page.
	page int
	// rows is how many entries the source left out, or 0 once it left none out of a later load.
	rows int
}

// gaps are the pages of a listing with entries left out, in page order. The rows after such a page
// move up to close its gap.
type gaps []gap

// Gone reports whether a row was loading at the end of the page and the page has no row for it. [Shift.Row]
// means nothing for such a row.
//
// Parameters:
//   - row: the row's index before the page loaded.
//
// Returns:
//   - bool: whether no row took its place.
func (s Shift) Gone(row int) bool {
	return row < s.from && row >= s.from+s.by
}

// Row returns where a row is after the shift.
//
// Parameters:
//   - row: the row's index before the page loaded.
//
// Returns:
//   - int: its index now.
func (s Shift) Row(row int) int {
	if row < s.from {
		return row
	}

	return row + s.by
}

// before returns how many entries the pages before a page left out.
//
// Parameters:
//   - page: the index of the page.
//
// Returns:
//   - int: the entries.
func (g *gaps) before(page int) int {
	rows := 0

	for _, held := range *g {
		if held.page >= page {
			break
		}

		rows += held.rows
	}

	return rows
}

// locate returns the page a row is on and its place there.
//
// Parameters:
//   - row: the index of the row.
//   - size: how many entries a page covers.
//
// Returns:
//   - page: the index of the page.
//   - place: the row's place on the page, from 0.
//
//nolint:nonamedreturns // Same-type returns need names.
func (g *gaps) locate(row, size int) (page, place int) {
	for _, held := range *g {
		if row < (held.page+1)*size-held.rows {
			break
		}

		row += held.rows
	}

	return row / size, row % size
}

// set records how many entries a page left out, in place of what an earlier load of it left out.
//
// Parameters:
//   - page: the index of the page.
//   - rows: how many entries it left out.
//   - covered: how many entries of the listing the page covers, with those it left out.
//   - size: how many entries a full page covers.
//
// Returns:
//   - Shift: how the rows after the page move.
func (g *gaps) set(page, rows, covered, size int) Shift {
	held := 0

	at, found := slices.BinarySearchFunc(*g, page, func(held gap, page int) int { return cmp.Compare(held.page, page) })
	if found {
		held = (*g)[at].rows
	}

	if rows == held {
		return Shift{from: 0, by: 0}
	}

	// The rows shown so far come from the earlier load, which covered a full page. The new load can cover
	// fewer entries when the library shrank.
	if held > 0 {
		covered = size
	}

	shift := Shift{from: page*size - g.before(page) + covered - held, by: held - rows}

	if found {
		(*g)[at].rows = rows
	} else {
		*g = slices.Insert(*g, at, gap{page: page, rows: rows})
	}

	return shift
}

// within returns how many of a listing's first entries were left out. A page the listing ends on counts no
// more entries than the listing has on it, such as after the library shrank.
//
// Parameters:
//   - end: how many entries the listing holds.
//   - size: how many entries a page covers.
//
// Returns:
//   - int: the entries, at most end.
func (g *gaps) within(end, size int) int {
	last := end / size
	whole := g.before(last)

	return whole + min(g.before(last+1)-whole, end%size)
}
