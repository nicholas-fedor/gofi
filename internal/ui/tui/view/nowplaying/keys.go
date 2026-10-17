// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// ViewKey opens and closes the Now playing view, as the keymap board's playback keys bind it.
const ViewKey = "o"

// Key handles the keys that open and close the Now playing view: the view key opens it while it
// is closed, and the view key and esc close it while it shows. Every other key is left to the
// caller, which decides what reaches the model past the open view.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the key opened or closed the view.
func (s *State) Key(key string) bool {
	if !s.Open {
		s.Open = key == ViewKey

		return s.Open
	}

	if key == ViewKey || key == keymap.Esc {
		s.Open = false

		return true
	}

	return false
}
