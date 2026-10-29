// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// Key handles a key press of the album detail:
//   - enter plays the album from the track under the cursor.
//   - a adds that track to the queue.
//   - A adds the whole album.
//   - esc asks the caller to go back to the album list.
//   - the list keys move the cursor.
//
// Every other key is the caller's, such as the playback keys and the tab keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the play command or a BackMsg, or nil.
//   - bool: whether the key was the detail's to handle.
func (s *State) Key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.addTrack(), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.addAlbum(), true
	case keymap.Esc:
		return detail.Back, true
	default:
		return nil, s.list.Move(key)
	}
}
