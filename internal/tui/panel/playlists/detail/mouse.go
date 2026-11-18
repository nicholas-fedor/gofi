// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
)

// Click acts on a click of one of the detail's zones.
//
// A row selects its track. Play and Shuffle play the playlist from its first track that can play,
// and Shuffle turns shuffle on first. Add to queue adds the playlist, as A does. The back hint is
// the caller's, which closes the detail as esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the detail's.
func (d *Detail) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case detail.RowZone:
		d.list.Point(zone.Index)

		return nil, true
	case detail.PlayZone:
		if len(d.list.Tracks) == 0 {
			return nil, true
		}

		return detail.Play(zone, d.call, d.ctrl, d.queue()), true
	case detail.AddZone:
		return d.addAlbum(), true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a track, which selects the track and plays from it.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is a track of the detail.
func (d *Detail) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(detail.RowZone)
	if !ok {
		return nil, false
	}

	d.list.Point(zone.Index)

	return d.play(), true
}

// Scroll acts on a step of the wheel over a track, which moves the cursor as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - bool: whether the zone is a track of the detail.
func (d *Detail) Scroll(tag any, key string) bool {
	if _, ok := tag.(detail.RowZone); !ok {
		return false
	}

	d.list.Move(key)

	return true
}

// Backs reports whether a zone is the detail's way back, whose click closes the detail.
//
// Parameters:
//   - tag: the tag of the zone.
//
// Returns:
//   - bool: whether it is the back hint.
func (*Detail) Backs(tag any) bool {
	_, ok := tag.(detail.BackZone)

	return ok
}
