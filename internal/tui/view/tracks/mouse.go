// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// RowZone is a row of the Tracks view. A click selects the track, and a double-click plays it.
// The wheel moves the cursor.
type RowZone struct {
	// Index is the track's place in the listing.
	Index int
}

// Click acts on a click. While a menu shows, it takes every click: one on an entry chooses it, as
// enter does with the cursor on it, and one outside the menu closes it. Otherwise a click on a row
// selects the track, and one on a picker opens its menu, as ctrl+s and ctrl+o do.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or what an entry chosen starts,
//     or nil.
//   - bool: whether the click is the Tracks view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Click(tag); ok {
		return cmd, true
	}

	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	return s.point(zone.Index), true
}

// DoubleClick acts on a double-click of a row: it plays the track, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show and the play command, or nil.
//   - bool: whether the zone is one the Tracks view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	load := s.point(zone.Index)
	play, _ := s.Key(keymap.Enter, "")

	return tea.Batch(load, play), true
}

// Scroll acts on a step of the wheel, as the arrow keys do: over a row it moves the list's
// cursor, and over the open menu it moves the menu's cursor. While a menu shows, the wheel
// elsewhere does nothing.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for no zone.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
//   - bool: whether the step is the Tracks view's.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Scroll(tag, key); ok {
		return cmd, true
	}

	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	cmd, _ := s.Key(key, "")

	return cmd, true
}

// point puts the cursor on a track a click picked, keeping the rows that show where they are.
// It asks for the tracks the list may now show.
//
// Parameters:
//   - index: the track's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
func (s *State) point(index int) tea.Cmd {
	s.list.Point(index)

	return s.load()
}
