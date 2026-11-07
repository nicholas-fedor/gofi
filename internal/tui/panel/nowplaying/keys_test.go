// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestKey covers the keys that open and close the view:
//   - o opens it and closes it.
//   - esc closes it.
//   - any other key is left to the caller whether the view shows or not.
func TestKey(t *testing.T) {
	t.Parallel()

	// tests lists a key pressed with the view open or closed, whether the view takes it, and
	// whether the view shows afterwards.
	tests := []struct {
		// name names the case.
		name string
		// key is the key press, as [tea.KeyPressMsg.String] names it.
		key string
		// open reports whether the view shows before the key.
		open bool
		// taken reports whether the view takes the key.
		taken bool
		// wantOpen reports whether the view shows after the key.
		wantOpen bool
	}{
		{name: "o opens", key: keymap.NowPlaying, open: false, taken: true, wantOpen: true},
		{name: "esc while closed", key: keymap.Esc, open: false, taken: false, wantOpen: false},
		{name: "a list key while closed", key: keymap.Enter, open: false, taken: false, wantOpen: false},
		{name: "o closes", key: keymap.NowPlaying, open: true, taken: true, wantOpen: false},
		{name: "esc closes", key: keymap.Esc, open: true, taken: true, wantOpen: false},
		{name: "space is left to the caller", key: keymap.Space, open: true, taken: false, wantOpen: true},
		{name: "enter is left to the caller", key: keymap.Enter, open: true, taken: false, wantOpen: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			view := State{rt: nil, deps: Deps{}, Output: output.Device{}, shown: tt.open}

			cmd, taken := view.Key(tt.key, "")
			assert.Nil(t, cmd)
			assert.Equal(t, tt.taken, taken, "taken")
			assert.Equal(t, tt.wantOpen, view.Showing(), "open")
		})
	}
}
