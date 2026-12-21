// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

// Holding reports whether the cursor still waits for the row [List.Refresh] held, so the row under
// it is not yet the one it settles on.
//
// Returns:
//   - bool: whether the cursor waits for its row.
func (l *List[T]) Holding() bool {
	return l.held != nil
}

// Refresh lists the same listing again in place under a generation, such as after the source's rows
// changed behind the view.
//
// It empties the rows, but keeps the cursor and the window where they are. The cursor goes back to
// the row it was on once that row loads among the rows around it, since rows added or removed
// before it move it by a few rows.
//
// It drops the rows the user picked, which are kept by their place in the listing.
//
// Parameters:
//   - gen: the current generation of the source set.
//   - same: reports whether a loaded row is the one the cursor was on.
func (l *List[T]) Refresh(gen uint64, same func(held, row *T) bool) {
	l.held = nil

	if row, ok := l.Focused(); ok {
		l.held = func(other *T) bool { return same(&row, other) }
	}

	l.gen = gen

	l.Selection.Clear()
	l.Window.Reset()
	l.startOver()
}

// rejoin puts the cursor back on the row Refresh held, once a loaded row is that row.
func (l *List[T]) rejoin() {
	if l.held == nil {
		return
	}

	index, ok := l.Find(l.held)
	if !ok {
		return
	}

	l.held = nil

	l.Point(index)
}
