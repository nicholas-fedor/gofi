// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// ExtendTo puts the cursor on a row a click picked and picks the rows from the anchor to it, in
// place of the rows picked before, as shift and a click do. While nothing is picked, the range
// starts at the row under the cursor before the click.
//
// Parameters:
//   - index: the row, from 0.
func (l *List[T]) ExtendTo(index int) {
	from := l.pos.Cursor

	l.Point(index)
	l.sel.Range(from, l.pos.Cursor)
}

// Picked returns the loaded rows the user picked, in listing order. A picked row that has not
// loaded is left out.
//
// Returns:
//   - []T: the rows, or nil while nothing is picked.
func (l *List[T]) Picked() []T {
	var rows []T

	for _, index := range l.sel.Indices() {
		if row, ok := l.Row(index); ok {
			rows = append(rows, row)
		}
	}

	return rows
}

// SelectAt puts the cursor on a row a click picked, and picks it, or drops it while it is picked,
// as ctrl and a click do.
//
// Parameters:
//   - index: the row, from 0.
func (l *List[T]) SelectAt(index int) {
	l.Point(index)

	if _, ok := l.Focused(); ok {
		l.sel.Toggle(l.pos.Cursor)
	}
}

// Selected reports whether the user picked a row.
//
// Parameters:
//   - index: the row, from 0.
//
// Returns:
//   - bool: whether the row is picked.
func (l *List[T]) Selected(index int) bool {
	return l.sel.Has(index)
}

// Selecting returns how many rows the user picked.
//
// Returns:
//   - int: the count, 0 while nothing is picked.
func (l *List[T]) Selecting() int {
	return l.sel.Len()
}

// SelectKey acts on a key that picks rows:
//   - t picks the loaded row under the cursor, or drops it while it is picked.
//   - shift and up or down move the cursor and pick the rows from the anchor to it, in place of
//     the rows picked before. While nothing is picked, the range starts at the row the cursor
//     leaves.
//   - esc drops every row picked.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the list took the key. It leaves every other key, and esc while nothing is
//     picked.
func (l *List[T]) SelectKey(key string) bool {
	from := l.pos.Cursor

	switch key {
	case keymap.Select:
		if _, ok := l.Focused(); ok {
			l.sel.Toggle(from)
		}
	case keymap.SelectUp:
		l.Move(keymap.Up)
		l.sel.Range(from, l.pos.Cursor)
	case keymap.SelectDown:
		l.Move(keymap.Down)
		l.sel.Range(from, l.pos.Cursor)
	case keymap.Esc:
		picked := l.sel.Len() > 0
		l.sel.Clear()

		return picked
	default:
		return false
	}

	return true
}

// Unselect drops every row the user picked, as a plain click does.
func (l *List[T]) Unselect() {
	l.sel.Clear()
}
