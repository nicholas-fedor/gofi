// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// Click acts on a click of one of the album detail's zones:
//   - a row selects its track.
//   - Play and Shuffle play the album from its first track, Shuffle with shuffle turned on first.
//   - Add to queue adds the album, as A does.
//   - the back hint asks the caller to go back to the album list, as esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the album detail's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case detail.RowZone:
		s.list.Point(zone.Index)

		return nil, true
	case detail.PlayZone:
		if len(s.list.Tracks) == 0 {
			return nil, true
		}

		return detail.Play(zone, s.deps.Call, s.deps.Ctrl, playback.QueueOf(s.list.Tracks)), true
	case detail.AddZone:
		return s.addAlbum(), true
	case detail.BackZone:
		return detail.Back, true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a track row: it selects the track and plays the album
// from it, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is one the album detail plays from.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(detail.RowZone)
	if !ok {
		return nil, false
	}

	s.list.Point(zone.Index)

	return s.play(), true
}

// Scroll acts on a step of the wheel over a track row: it moves the cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since moving the cursor starts nothing.
//   - bool: whether the zone is one the album detail scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(detail.RowZone); !ok {
		return nil, false
	}

	s.list.Move(key)

	return nil, true
}
