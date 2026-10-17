// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	tea "charm.land/bubbletea/v2"
)

// RowZone is a result row of the Search view. A click selects the result, a double-click plays
// or opens it, and the wheel moves the cursor.
type RowZone struct {
	// row is the result the row shows.
	row rowKey
}

// GroupZone is a group's header in the Search view, which a click scopes the search to.
type GroupZone struct {
	// Key is the Key of the group's source.
	Key string
}

// ScopeZone is the scope at the right of the open search box, which a click moves on.
type ScopeZone struct{}

// Click acts on a click of one of the Search view's zones: a row moves the focus to the results
// and selects its result, a group's header searches its source alone, as its see all does, or
// every source again while one source is searched, and the scope searches the next scope, as ]
// does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command that starts the search in a new scope, or nil.
//   - bool: whether the zone is the Search view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case RowZone:
		s.cursor = zone.row
		s.follow()

		s.typing = false

		return nil, true
	case GroupZone:
		if s.scope != "" {
			return s.setScope(""), true
		}

		return s.setScope(zone.Key), true
	case ScopeZone:
		return s.cycleScope(1), true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a row: it selects the result and plays or opens it, as
// enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command enter starts on the result, or nil.
//   - bool: whether the zone is one the Search view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	s.Click(tag)

	return s.enter(), true
}

// Scroll acts on a step of the wheel over a row: it moves the focus to the results and the
// cursor across them, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, as the movement keys start no command.
//   - bool: whether the zone is one the Search view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	s.typing = false
	s.move(key)

	return nil, true
}
