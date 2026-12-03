// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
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

// Key acts on a key that picks rows of a list:
//   - t picks the loaded row under the cursor, or drops it while it is picked.
//   - shift and up or down move the cursor and pick the rows from the anchor to it, in place of
//     the rows picked before. While nothing is picked, the range starts at the row the cursor
//     leaves.
//   - esc drops every row picked.
//
// Parameters:
//   - key: the key press.
//   - cursor: returns the row under the cursor, and whether it holds a row the user can pick,
//     such as one that has loaded.
//   - move: moves the cursor as an arrow key names it, and returns the row it lands on.
//
// Returns:
//   - bool: whether the key picked rows. It leaves every other key, and esc while nothing is
//     picked.
func (s *Selection) Key(key string, cursor func() (int, bool), move func(key string) int) bool {
	at, pickable := cursor()

	switch key {
	case keymap.Select:
		if pickable {
			s.Toggle(at)
		}
	case keymap.SelectUp:
		s.Range(at, move(keymap.Up))
	case keymap.SelectDown:
		s.Range(at, move(keymap.Down))
	case keymap.Esc:
		picked := s.Len() > 0
		s.Clear()

		return picked
	default:
		return false
	}

	return true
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
