// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	tea "charm.land/bubbletea/v2"
)

// RowZone is a station row of the Radio view. A click selects the station, and a double-click
// plays it. The wheel moves the cursor.
type RowZone struct {
	// Index is the station's place in the list.
	Index int
}

// ButtonZone is a button in the Radio panel's top border, which does what its key does.
type ButtonZone struct {
	// Key is the Radio view's key the button stands for.
	Key string
}

// Click acts on a click of one of the Radio view's zones. While a picker's menu of Browse shows,
// the menu takes every click. A row selects its station, keeping the stations that show where
// they are. A button does what its key does. A zone of Browse acts on Browse.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if s.Menu() {
		return s.browse.menuClick(tag), true
	}

	switch zone := tag.(type) {
	case RowZone:
		s.pos.Point(zone.Index, s.listRows(), len(s.stations))

		return nil, true
	case ButtonZone:
		cmd, _ := s.Key(zone.Key, "")

		return cmd, true
	default:
		if s.browse == nil {
			return nil, false
		}

		return s.browse.Click(tag)
	}
}

// DoubleClick acts on a double-click of a row: it selects the station and plays it, as enter
// does. A double-click of a station Browse found plays it. While a picker's menu of Browse shows,
// a double-click does nothing.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if s.Menu() {
		return nil, true
	}

	if _, ok := tag.(RowZone); !ok {
		if s.browse == nil {
			return nil, false
		}

		return s.browse.DoubleClick(tag)
	}

	s.Click(tag)

	return s.withStation(play), true
}

// Scroll acts on a step of the wheel over a row: it moves the cursor, as the arrow keys do. Over
// a picker's open menu of Browse, it moves the menu's cursor.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if s.Menu() {
		return s.browse.menuScroll(tag, key), true
	}

	if _, ok := tag.(RowZone); !ok {
		if s.browse == nil {
			return nil, false
		}

		return s.browse.Scroll(tag, key)
	}

	s.move(key)

	return nil, true
}
