// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"maps"
	"slices"
)

// Selection is the rows of one list the user picked, by their place in the list, as desktop
// lists select: a row toggles on its own, and a range runs from the anchor, the row last toggled
// or the row where the range started. Its zero value selects nothing.
//
// It holds no lock, so only the update loop may use it.
type Selection struct {
	// picked holds the places of the rows picked, or is nil before the first pick.
	picked map[int]struct{}
	// anchor is the row a range runs from.
	anchor int
}

// Clear drops every row from the selection.
func (s *Selection) Clear() {
	s.picked = nil
}

// Has reports whether a row is picked.
//
// Parameters:
//   - index: the row's place in the list.
//
// Returns:
//   - bool: whether the row is picked.
func (s *Selection) Has(index int) bool {
	_, ok := s.picked[index]

	return ok
}

// Indices returns the places of the rows picked, in list order.
//
// Returns:
//   - []int: the places, or nil while nothing is picked.
func (s *Selection) Indices() []int {
	if len(s.picked) == 0 {
		return nil
	}

	return slices.Sorted(maps.Keys(s.picked))
}

// Len returns how many rows are picked.
//
// Returns:
//   - int: the count.
func (s *Selection) Len() int {
	return len(s.picked)
}

// Range picks the rows from the anchor to a row, in place of the rows picked before. While
// nothing is picked, the range starts at from, which becomes the anchor.
//
// Parameters:
//   - from: where the range starts while nothing is picked, such as the cursor before it moves.
//   - to: the row the range ends at.
func (s *Selection) Range(from, to int) {
	if len(s.picked) == 0 {
		s.anchor = from
	}

	low, high := min(s.anchor, to), max(s.anchor, to)

	s.picked = make(map[int]struct{}, high-low+1)

	for i := low; i <= high; i++ {
		s.picked[i] = struct{}{}
	}
}

// Toggle picks a row, or drops it while it is picked. The row becomes the anchor.
//
// Parameters:
//   - index: the row's place in the list.
func (s *Selection) Toggle(index int) {
	s.anchor = index

	if s.Has(index) {
		delete(s.picked, index)

		return
	}

	if s.picked == nil {
		s.picked = make(map[int]struct{})
	}

	s.picked[index] = struct{}{}
}
