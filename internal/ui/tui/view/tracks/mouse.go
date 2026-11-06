// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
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
	if s.Menu() {
		return s.menuClick(tag), true
	}

	switch zone := tag.(type) {
	case RowZone:
		return s.point(zone.Index), true
	case menu.PickerZone:
		if zone.Menu == menu.Sources {
			s.openSources()
		} else {
			s.openSorts()
		}

		return nil, true
	default:
		return nil, false
	}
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
	if s.Menu() {
		if inMenu(tag) {
			s.bar.Key(key, s.entries(s.bar.Showing()))
		}

		return nil, true
	}

	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	cmd, _ := s.Key(key, "")

	return cmd, true
}

// menuClick acts on a click while a menu shows: one on an entry chooses it, one on the menu's box
// does nothing, and one anywhere else closes the menu.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: what the entry chosen starts, or nil.
func (s *State) menuClick(tag any) tea.Cmd {
	switch zone := tag.(type) {
	case menu.ItemZone:
		open := s.bar.Showing()

		s.bar.Point(zone.Index)

		at, _ := s.bar.Key(keymap.Enter, s.entries(open))
		if at < 0 {
			return nil
		}

		return s.choose(open, at)
	case menu.BoxZone:
		return nil
	default:
		s.bar.Close()

		return nil
	}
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

// inMenu reports whether a zone belongs to the open menu: its entries and its box.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: true for the menu's box and its entries.
func inMenu(tag any) bool {
	switch tag.(type) {
	case menu.ItemZone, menu.BoxZone:
		return true
	default:
		return false
	}
}
