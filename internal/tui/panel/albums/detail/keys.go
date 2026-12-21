// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Key acts on a key press of the album detail. enter plays the album from the track under the
// cursor, or the tracks the user picked. a adds that track or the tracks picked, and A adds the
// album. esc closes the detail, and the list keys move the cursor.
//
// t, shift and up or down pick tracks, and esc drops them before it closes the detail. It leaves
// every other key, such as [ and ] for another source, to the Albums view.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the detail took the key.
func (d *Detail) Key(key string) (tea.Cmd, bool) {
	if d.list.SelectKey(key) {
		return nil, true
	}

	switch key {
	case keymap.Enter:
		return d.play(), true
	case keymap.Add:
		return d.EnqueueTrack(view.AddToQueue), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return d.addAlbum(), true
	case keymap.Esc:
		d.Close()

		return nil, true
	default:
		return nil, d.list.Move(key)
	}
}
