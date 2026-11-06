// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// detailClick acts on a click of one of the album detail's zones:
//   - a row selects its track.
//   - Play and Shuffle play the album from its first track, Shuffle with shuffle turned on first.
//   - Add to queue adds the album, as A does.
//   - the back hint closes the detail, as esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the album detail's.
func (s *State) detailClick(tag any) (tea.Cmd, bool) {
	list := &s.detail.list

	switch zone := tag.(type) {
	case detail.RowZone:
		list.Point(zone.Index)

		return nil, true
	case detail.PlayZone:
		if len(list.Tracks) == 0 {
			return nil, true
		}

		return detail.Play(zone, s.rt.Call, s.rt.Player, playback.QueueOf(list.Tracks)), true
	case detail.AddZone:
		return s.detailAddAlbum(), true
	case detail.BackZone:
		s.CloseDetail()

		return nil, true
	default:
		return nil, false
	}
}

// detailDoubleClick acts on a double-click of a track row: it selects the track and plays the
// album from it, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is one the album detail plays from.
func (s *State) detailDoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(detail.RowZone)
	if !ok {
		return nil, false
	}

	s.detail.list.Point(zone.Index)

	return s.detailPlay(), true
}

// detailKey acts on a key press of the album detail: enter plays the album from the track under
// the cursor, a adds that track and A the album, esc closes the detail, [ and ] ask for another
// source, and the list keys move the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the detail took the key.
func (s *State) detailKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.detailPlay(), true
	case keymap.Add:
		return s.detailAddTrack(), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.detailAddAlbum(), true
	case keymap.Esc:
		s.CloseDetail()

		return nil, true
	case keymap.PrevSource, keymap.NextSource:
		return s.pickers.Key(key)
	default:
		return nil, s.detail.list.Move(key)
	}
}

// detailScroll acts on a step of the wheel over a track row: it moves the cursor, as the arrow
// keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since moving the cursor starts nothing.
//   - bool: whether the zone is one the album detail scrolls.
func (s *State) detailScroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(detail.RowZone); !ok {
		return nil, false
	}

	s.detail.list.Move(key)

	return nil, true
}
