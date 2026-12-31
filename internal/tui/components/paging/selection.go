// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"cmp"
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Selection is the rows of one list the user picked.
//
// A row toggles on its own. A range runs from the anchor, the row last toggled or the row where the
// range started. A list keys its rows by their place, or by an ID that keeps to a row as rows move,
// such as a queue entry's. The zero value selects nothing.
//
// It holds no lock, so only the update loop may use it.
type Selection[K cmp.Ordered] struct {
	// picked holds the keys of the rows picked, or is nil before the first pick.
	picked map[K]struct{}
	// anchor is the row a range runs from.
	anchor K
}

// Clear drops every row from the selection.
func (s *Selection[K]) Clear() {
	s.picked = nil
}

// Has reports whether a row is picked.
//
// Parameters:
//   - key: the row's key.
//
// Returns:
//   - bool: whether the row is picked.
func (s *Selection[K]) Has(key K) bool {
	_, ok := s.picked[key]

	return ok
}

// Key acts on a key that picks rows of a list:
//   - t picks the loaded row under the cursor, or drops it while it is picked.
//   - shift and up or down move the cursor and pick the rows from the anchor to it, in place of the
//     rows picked before. While nothing is picked, the range starts at the row the cursor leaves.
//   - esc drops every row picked.
//
// Parameters:
//   - key: the key press.
//   - cursor: returns the row under the cursor, and whether it holds a row the user can pick, such
//     as one that has loaded.
//   - move: moves the cursor as an arrow key names it, and returns the row the cursor is then on.
//   - run: returns the rows from one row to another, both included.
//
// Returns:
//   - bool: whether the key picked rows. It leaves every other key, and esc while nothing is
//     picked.
func (s *Selection[K]) Key(
	key string, cursor func() (K, bool), move func(key string) K, run func(from, to K) []K,
) bool {
	at, pickable := cursor()

	switch key {
	case keymap.Select:
		if pickable {
			s.Toggle(at)
		}
	case keymap.SelectUp:
		s.Range(at, move(keymap.Up), run)
	case keymap.SelectDown:
		s.Range(at, move(keymap.Down), run)
	case keymap.Esc:
		picked := s.Len() > 0
		s.Clear()

		return picked
	default:
		return false
	}

	return true
}

// Keys returns the keys of the rows picked, in their order, which is the list's for rows keyed by
// their place.
//
// Returns:
//   - []K: the keys, or nil while nothing is picked.
func (s *Selection[K]) Keys() []K {
	if len(s.picked) == 0 {
		return nil
	}

	return slices.Sorted(maps.Keys(s.picked))
}

// Len returns how many rows are picked.
//
// Returns:
//   - int: the count.
func (s *Selection[K]) Len() int {
	return len(s.picked)
}

// Range picks the rows from the anchor to a row, in place of the rows picked before. While nothing
// is picked, the range starts at from, which becomes the anchor.
//
// Parameters:
//   - from: where the range starts while nothing is picked, such as the cursor before it moves.
//   - to: the row the range ends at.
//   - run: returns the rows from one row to another, both included, in either order. [Places] is
//     one for rows keyed by their place.
func (s *Selection[K]) Range(from, to K, run func(from, to K) []K) {
	if len(s.picked) == 0 {
		s.anchor = from
	}

	rows := run(s.anchor, to)

	s.picked = make(map[K]struct{}, len(rows))
	for _, row := range rows {
		s.picked[row] = struct{}{}
	}
}

// Move gives each picked row and the anchor a new key, such as when the places of a list's rows change.
//
// Parameters:
//   - to: returns the new key of a row, or false to drop the row from the picked ones. When it drops the
//     anchor, the picked row next to it becomes the anchor.
func (s *Selection[K]) Move(to func(key K) (K, bool)) {
	anchor, found := to(s.anchor)
	moved := make(map[K]struct{}, len(s.picked))

	for _, key := range s.Keys() {
		at, stays := to(key)
		if !stays {
			continue
		}

		moved[at] = struct{}{}

		// A range lies on one side of its anchor. The keys come in order, so this ends on the last row
		// before the anchor, or on the first one after it.
		if !found {
			anchor, found = at, key > s.anchor
		}
	}

	s.anchor, s.picked = anchor, moved
}

// Toggle picks a row, or drops it while it is picked, and makes it the anchor.
//
// Parameters:
//   - key: the row's key.
func (s *Selection[K]) Toggle(key K) {
	s.anchor = key

	if s.Has(key) {
		delete(s.picked, key)

		return
	}

	if s.picked == nil {
		s.picked = make(map[K]struct{})
	}

	s.picked[key] = struct{}{}
}

// Places returns the places from one row to another, both included, for rows keyed by their place.
//
// Parameters:
//   - from: one row's place.
//   - to: the other's.
//
// Returns:
//   - []int: the places, from the lower up.
func Places(from, to int) []int {
	low, high := min(from, to), max(from, to)

	places := make([]int, 0, high-low+1)
	for i := low; i <= high; i++ {
		places = append(places, i)
	}

	return places
}
