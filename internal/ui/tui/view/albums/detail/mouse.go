// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// Click acts on a click of one of the album detail's zones:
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
func (d *Detail) Click(tag any) (tea.Cmd, bool) {
	list := &d.list

	switch zone := tag.(type) {
	case detail.RowZone:
		list.Point(zone.Index)

		return nil, true
	case detail.PlayZone:
		if len(list.Tracks) == 0 {
			return nil, true
		}

		return detail.Play(zone, d.rt.Call, d.rt.Player, playback.QueueOf(list.Tracks)), true
	case detail.AddZone:
		return d.addAlbum(), true
	case detail.BackZone:
		d.Close()

		return nil, true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a track row: it selects the track and plays the
// album from it, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is one the album detail plays from.
func (d *Detail) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(detail.RowZone)
	if !ok {
		return nil, false
	}

	d.list.Point(zone.Index)

	return d.play(), true
}

// Scroll acts on a step of the wheel over a track row: it moves the cursor, as the arrow
// keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since moving the cursor starts nothing.
//   - bool: whether the zone is one the album detail scrolls.
func (d *Detail) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(detail.RowZone); !ok {
		return nil, false
	}

	d.list.Move(key)

	return nil, true
}
