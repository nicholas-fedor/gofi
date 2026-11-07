// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles the keys that open and close the Now playing view: the view key opens it while it
// is closed, and the view key and esc close it while it shows. Every other key is left to the
// caller, which decides what reaches the model past the open view.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: unused, as the view types nothing.
//
// Returns:
//   - tea.Cmd: nil, as opening and closing start no command.
//   - bool: whether the key opened or closed the view.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if !s.shown {
		s.shown = key == keymap.NowPlaying

		return nil, s.shown
	}

	if key == keymap.NowPlaying || key == keymap.Esc {
		s.shown = false

		return nil, true
	}

	return nil, false
}
