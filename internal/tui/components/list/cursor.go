// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"math"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
)

// Cursor returns the row the cursor is on.
//
// Returns:
//   - int: the cursor's row, from 0.
func (l *List[T]) Cursor() int {
	return l.pos.Cursor
}

// Move moves the cursor as a list key does, such as down or page down, and scrolls to show it. The
// cursor then waits for no row a refresh held.
//
// Parameters:
//   - key: the key press.
func (l *List[T]) Move(key string) {
	l.held = nil

	count, bound := l.reach()

	l.pos.Cursor = paging.Moved(l.pos.Cursor, count, l.rows, key)
	l.pos.Show(l.rows, bound)
}

// Point puts the cursor on a row a click picked and leaves the rows that show where they are.
// The cursor then waits for no row a refresh held.
//
// Parameters:
//   - index: the row, from 0.
func (l *List[T]) Point(index int) {
	l.held = nil

	l.pos.Point(index, l.rows, l.Bound())
	l.keepCursor()
}

// Resize takes how many rows show at once. A window a scrollbar or the wheel moved stays where it
// is, and any other window keeps the cursor in view.
//
// Parameters:
//   - rows: how many rows fit.
func (l *List[T]) Resize(rows int) {
	l.rows = max(rows, 0)
	l.keepCursor()
}

// Trail sets how many rows follow the listing's last row once its end is known, such as the row
// that creates a playlist.
//
// The cursor moves onto them as it moves onto the listing's own rows. The caller puts the cursor
// back within the rows it can be on afterwards.
//
// Parameters:
//   - rows: how many rows follow, or 0 for none.
func (l *List[T]) Trail(rows int) {
	l.trail = max(rows, 0)
}

// ScrollTo shows the window that starts at first, with the cursor kept on its row, which may then
// lie outside the window.
//
// Parameters:
//   - first: the first row to show.
//   - visible: how many rows the panel shows.
func (l *List[T]) ScrollTo(first, visible int) {
	l.pos.ScrollTo(first, visible, l.scrollRows())
}

// Visible returns where the cursor and the first visible row are for a panel that shows visible
// rows.
//
// The window shows the cursor unless a scrollbar or the wheel moved it away. It changes nothing,
// since the update loop keeps the position. The rows that follow the listing's last row count.
//
// Parameters:
//   - visible: how many rows the panel shows.
//
// Returns:
//   - paging.Position: the cursor and the first visible row.
func (l *List[T]) Visible(visible int) paging.Position {
	return paging.Position{Cursor: l.pos.Cursor, Offset: l.pos.Shown(visible, l.scrollRows()), Free: l.pos.Free}
}

// Wheel scrolls the list 3 rows for a step of the wheel, and leaves the cursor on its row.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (l *List[T]) Wheel(key string) {
	l.pos.Wheel(key, l.rows, l.scrollRows())
}

// Extent returns how many rows a scrollbar counts. Those are the rows that have loaded and the rows
// that follow the listing's last row once its end is known.
//
// Returns:
//   - int: the rows.
func (l *List[T]) Extent() int {
	length, more := l.Length()
	if more {
		return length
	}

	return length + l.trail
}

// scrollRows returns the rows the list scrolls through, or [math.MaxInt] for no bound while more
// may follow.
//
// Returns:
//   - int: the rows.
func (l *List[T]) scrollRows() int {
	_, bound := l.reach()

	return bound
}

// shift keeps the cursor, the window, and the picked rows on their rows after a page moved them. A row
// picked while it was loading is dropped when the page has no row for it.
//
// Parameters:
//   - moved: how the rows moved.
func (l *List[T]) shift(moved catalog.Shift) {
	if moved == (catalog.Shift{}) {
		return
	}

	l.pos.Cursor, l.pos.Offset = moved.Row(l.pos.Cursor), moved.Row(l.pos.Offset)

	length, more := l.Length()

	l.Selection.Move(func(row int) (int, bool) {
		to := moved.Row(row)

		return to, !moved.Gone(row) && (more || to < length)
	})
}

// keepCursor keeps the cursor within the rows it can be on, and the window within the rows the list
// scrolls through. A window a scrollbar or the wheel moved stays where it is, and any other window
// shows the cursor.
func (l *List[T]) keepCursor() {
	count, bound := l.reach()

	l.pos.Cursor = max(min(l.pos.Cursor, count-1), 0)
	l.pos.Fit(l.rows, bound)
}

// reach returns how many rows the cursor can be on and how many the list scrolls through.
//
// The cursor can be on the rows known so far. Once the listing's end is known, it can also be on
// the rows that follow its last row.
//
// While more may follow and a page has failed, it can be on the row after the rows that loaded,
// which shows the failure. The list then scrolls to show that row.
//
// Returns:
//   - count: the rows the cursor can be on.
//   - bound: the rows the list scrolls through, or [math.MaxInt] for no bound while more may
//     follow.
//
//nolint:nonamedreturns // Same-type returns need names.
func (l *List[T]) reach() (count, bound int) {
	length, more := l.Length()

	switch {
	case more && l.Err() != nil:
		return length + 1, math.MaxInt
	case more:
		return length, math.MaxInt
	default:
		return length + l.trail, length + l.trail
	}
}
