// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Ends are the rows a listing shows where it has no row of its own to show: while nothing has
// loaded, once it turns out to hold nothing, and from the first row that failed to load.
type Ends struct {
	// Loading is the one row while the first page loads, such as one that names the source.
	Loading table.Row
	// Empty is the one row of a listing that holds nothing.
	Empty table.Row
	// Failed is the row where the first row that did not load would be.
	Failed table.Row
}

// Rows returns the visible rows of the listing. A loaded row shows as row makes it. A row still
// loading shows a dim ellipsis. While nothing has loaded, one row shows ends.Loading. After a
// failure, the first row that did not load shows ends.Failed, and the rows after it stay blank.
// A listing that holds nothing shows ends.Empty. Rows past the end of the listing stay blank.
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
	length, more := l.window.Length()
	rows := make([]table.Row, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		item, ok := l.window.Row(i)

		switch {
		case ok:
			rows = append(rows, row(&item))
		case length == 0 && !more:
			return append(rows, ends.Empty)
		case i >= length && !more:
			return rows
		case l.window.Err() != nil:
			return append(rows, ends.Failed)
		case length == 0:
			return append(rows, ends.Loading)
		default:
			rows = append(rows, table.Row{
				Cells: []string{style.GlyphPending}, Note: nil, Playing: false, Pending: true, Favorite: false,
			})
		}
	}

	return rows
}
