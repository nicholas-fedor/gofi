// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// RowZone is a station row of the Radio view. A click selects the station, a double-click plays
// it, and the wheel moves the cursor.
type RowZone struct {
	// Index is the station's place in the list.
	Index int
}

// ButtonZone is a button in the Radio panel's top border, which does what its key does.
type ButtonZone struct {
	// Key is the Radio view's key the button stands for.
	Key string
}

// Click acts on a click of one of the Radio view's zones: a row selects its station, keeping the
// stations that show where they are, and a button does what its key does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command a button's key starts, or nil.
//   - bool: whether the zone is the Radio view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case RowZone:
		s.pos.Point(zone.Index, s.listRows(), len(s.stations))

		return nil, true
	case ButtonZone:
		cmd, _ := s.Key(zone.Key)

		return cmd, true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a row: it selects the station and plays it, as enter
// does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is one the Radio view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	s.Click(tag)

	cmd, _ := s.Key(keymap.Enter)

	return cmd, true
}

// Scroll acts on a step of the wheel over a row: it moves the cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, as the list keys start no command.
//   - bool: whether the zone is one the Radio view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	cmd, _ := s.Key(key)

	return cmd, true
}
