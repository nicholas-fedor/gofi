// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Ends are the table rows a listing shows where it has no row of its own to show:
//   - while nothing has loaded.
//   - once it turns out to hold nothing.
//   - from the first row that failed to load.
type Ends struct {
	// Last are the rows after the listing's last row, such as the row that creates a playlist.
	// They also stand in place of Empty. Most listings have none.
	Last []table.Row
	// Loading is the one row while the first page loads, such as one that names the source.
	Loading table.Row
	// Empty is the one row of a listing that holds nothing.
	Empty table.Row
	// Failed is the row where the first row that did not load would be.
	Failed table.Row
}

// Gaps are the lines a listing drawn with lines of its own type R shows where it has no row of
// its own to show.
type Gaps[R any] struct {
	// Loading is the one line while the first page loads.
	Loading R
	// Failed is the line where the first row that did not load would be.
	Failed R
	// Pending is the line of a row still loading.
	Pending R
	// Empty are the lines of a listing that holds nothing: one note, or none for a listing that
	// then shows nothing at all.
	Empty []R
	// Last are the lines after the listing's last row, or none. They show once its end is in
	// view and stand in place of Empty.
	Last []R
}

// Rows returns the visible table rows of the listing, as [Lines] lays them out, with a dim
// ellipsis for each row still loading. A loaded row the user picked is marked selected.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - row: makes the table row of a loaded row.
//   - ends: the rows that stand for what has not loaded.
//
// Returns:
//   - []table.Row: the rows, from the first visible one down.
func (l *List[T]) Rows(first, visible int, row func(item *T) table.Row, ends *Ends) []table.Row {
	rows := Lines(l, first, visible, row, &Gaps[table.Row]{
		Loading: ends.Loading,
		Failed:  ends.Failed,
		Pending: table.Row{
			Cells: []string{style.GlyphPending}, Note: nil, Playing: false, Pending: true, Favorite: false,
			Failed: false, Selected: false,
		},
		Empty: []table.Row{ends.Empty},
		Last:  ends.Last,
	})

	for i := range rows {
		if _, loaded := l.Row(first + i); loaded {
			rows[i].Selected = l.Selection.Has(first + i)
		}
	}

	return rows
}

// Lines returns the visible lines of a listing. A loaded row shows as line makes it, and a row
// still loading as gaps.Pending. While nothing has loaded, one line shows gaps.Loading. After a
// failure, the first row that did not load shows gaps.Failed. The rows after it stay blank.
// Where the listing's end shows, gaps.Last follows its last row. A listing that holds nothing
// shows gaps.Last when it has any, and gaps.Empty otherwise. Rows past the end stay blank.
//
// Parameters:
//   - listing: the listing.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - line: makes the line of a loaded row.
//   - gaps: the lines that stand for what has not loaded.
//
// Returns:
//   - []R: the lines, from the first visible one down.
func Lines[T, R any](listing *List[T], first, visible int, line func(item *T) R, gaps *Gaps[R]) []R {
	length, more := listing.Length()
	lines := make([]R, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		item, ok := listing.Row(i)

		switch {
		case ok:
			lines = append(lines, line(&item))
		case i >= length && !more:
			return append(lines, gaps.end(i == length, length == 0)...)
		case listing.Err() != nil:
			return append(lines, gaps.Failed)
		case length == 0:
			return append(lines, gaps.Loading)
		default:
			lines = append(lines, gaps.Pending)
		}
	}

	return lines
}

// end returns the lines where a listing that has loaded ends: gaps.Last right after its last
// row, and otherwise gaps.Empty for a listing that holds nothing.
//
// Parameters:
//   - last: whether the line is the one right after the listing's last row.
//   - empty: whether the listing holds nothing.
//
// Returns:
//   - []R: the lines, or none.
func (g *Gaps[R]) end(last, empty bool) []R {
	switch {
	case last && len(g.Last) > 0:
		return g.Last
	case empty:
		return g.Empty
	default:
		return nil
	}
}
