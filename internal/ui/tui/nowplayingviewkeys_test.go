// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestNowPlayingViewKey covers the view's keys from the keymap board: o opens the view and
// closes it, esc closes it, the global and playback keys pass through to the model while it
// shows, the keys of another view close it and pass through, and the list keys do nothing.
func TestNowPlayingViewKey(t *testing.T) {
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
		{name: "o opens", key: nowViewKey, open: false, taken: true, wantOpen: true},
		{name: "esc while closed", key: keymap.Esc, open: false, taken: false, wantOpen: false},
		{name: "a list key while closed", key: keymap.Enter, open: false, taken: false, wantOpen: false},
		{name: "o closes", key: nowViewKey, open: true, taken: true, wantOpen: false},
		{name: "esc closes", key: keymap.Esc, open: true, taken: true, wantOpen: false},
		{name: "space plays", key: keymap.Space, open: true, taken: false, wantOpen: true},
		{name: "n skips", key: "n", open: true, taken: false, wantOpen: true},
		{name: "right seeks", key: keymap.Right, open: true, taken: false, wantOpen: true},
		{name: "shift+right seeks", key: "shift+right", open: true, taken: false, wantOpen: true},
		{name: "plus raises the volume", key: "+", open: true, taken: false, wantOpen: true},
		{name: "q quits", key: "q", open: true, taken: false, wantOpen: true},
		{name: "ctrl+c quits", key: keymap.Quit, open: true, taken: false, wantOpen: true},
		{name: "a library view", key: "2", open: true, taken: false, wantOpen: false},
		{name: "search", key: keymap.Search, open: true, taken: false, wantOpen: false},
		{name: "settings", key: settingsOpenKey, open: true, taken: false, wantOpen: false},
		{name: "the source menu", key: keymap.SourceMenu, open: true, taken: false, wantOpen: false},
		{name: "the sort menu", key: keymap.SortMenu, open: true, taken: false, wantOpen: false},
		{name: "enter", key: keymap.Enter, open: true, taken: true, wantOpen: true},
		{name: "j", key: "j", open: true, taken: true, wantOpen: true},
		{name: "add to queue", key: keymap.Add, open: true, taken: true, wantOpen: true},
		{name: "change source", key: "]", open: true, taken: true, wantOpen: true},
		{name: "list or grid", key: viewToggleKey, open: true, taken: true, wantOpen: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			view := nowPlayingView{open: tt.open}

			assert.Equal(t, tt.taken, view.key(tt.key), "taken")
			assert.Equal(t, tt.wantOpen, view.open, "open")
		})
	}
}
