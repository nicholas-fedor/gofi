// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// nowPlayingView is the state of the Now playing view, which shows the current track large in
// the main panel's place.
type nowPlayingView struct {
	// output is what the audio output plays through, which the view's Output row names, or the
	// zero device when the model was given none.
	output audio.Device
	// open reports whether the view shows in place of the open tab.
	open bool
}

// nowViewKey opens and closes the Now playing view, as the keymap board's playback keys bind it.
const nowViewKey = "o"

// key handles a key press for the Now playing view. The view key opens the view, and while it
// shows, the view key and esc close it. Only the global and playback keys reach the model past
// the open view, so the hidden tab's list keys do nothing. The keys that open another view or the
// source menu close the view first and then reach the model.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the view took the key, so the model must not handle it.
func (s *nowPlayingView) key(key string) bool {
	if !s.open {
		s.open = key == nowViewKey

		return s.open
	}

	switch {
	case key == nowViewKey, key == keymap.Esc:
		s.open = false

		return true
	case coverLeaves(key):
		s.open = false

		return false
	default:
		return !coverPasses(key)
	}
}
