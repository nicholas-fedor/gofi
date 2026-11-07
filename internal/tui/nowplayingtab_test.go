// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestNowViewSource covers the source line: a server the sidebar lists with its host, a source
// listed without a host, such as the local files, and a source the sidebar does not list, which
// shows its kind, as a radio station does.
func TestNowViewSource(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		designtest.ServerKey: "Navidrome · music.home.lan",
		source.LocalKey:      "Local",
		"jellyfin:1":         "Jellyfin",
		source.RadioKey:      "Internet radio",
		"plex:9":             "Plex",
	}

	for key, want := range tests {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, sourceTitle(designMenu(), (*accountstest.Accounts)(nil), key))
		})
	}
}

// TestNowPlayingKey covers the Now playing view's keys from the keymap board:
//   - o opens the view and closes it.
//   - esc closes it.
//   - the global and playback keys pass through to the model while it shows.
//   - the keys of another view close it and pass through.
//   - the list keys do nothing.
func TestNowPlayingKey(t *testing.T) {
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
		{name: "space plays", key: keymap.Space, open: true, taken: false, wantOpen: true},
		{name: "n skips", key: "n", open: true, taken: false, wantOpen: true},
		{name: "right seeks", key: keymap.Right, open: true, taken: false, wantOpen: true},
		{name: "shift+right seeks", key: "shift+right", open: true, taken: false, wantOpen: true},
		{name: "plus raises the volume", key: "+", open: true, taken: false, wantOpen: true},
		{name: "q quits", key: "q", open: true, taken: false, wantOpen: true},
		{name: "ctrl+c quits", key: keymap.Quit, open: true, taken: false, wantOpen: true},
		{name: "a library view", key: "2", open: true, taken: false, wantOpen: false},
		{name: "search", key: keymap.Search, open: true, taken: false, wantOpen: false},
		{name: "settings", key: keymap.Settings, open: true, taken: false, wantOpen: false},
		{name: "the source menu", key: keymap.SourceMenu, open: true, taken: false, wantOpen: false},
		{name: "the sort menu", key: keymap.SortMenu, open: true, taken: false, wantOpen: false},
		{name: "enter", key: keymap.Enter, open: true, taken: true, wantOpen: true},
		{name: "j", key: "j", open: true, taken: true, wantOpen: true},
		{name: "add to queue", key: keymap.Add, open: true, taken: true, wantOpen: true},
		{name: "change source", key: "]", open: true, taken: true, wantOpen: true},
		{name: "list or grid", key: keymap.ViewToggle, open: true, taken: true, wantOpen: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := newTestModel(t, "dark")
			if tt.open {
				m.view.nowPlaying.Show()
			}

			assert.Equal(t, tt.taken, m.nowPlayingKey(tt.key), "taken")
			assert.Equal(t, tt.wantOpen, m.view.nowPlaying.Showing(), "open")
		})
	}
}

// TestFollowOutput covers the device a snapshot names reaching the Output row of the Now playing
// view, as each part follows the snapshots, with Settings open. A switch to another rate, as an output that follows the tracks' rates
// makes, reaches it too. A snapshot that names no device leaves it as it is.
func TestFollowOutput(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	m.openSettings()

	device := output.Device{Backend: "PipeWire", Format: "float32", SampleRate: 44_100}
	m.setState(&playback.State{Output: device})
	assert.Equal(t, device, m.view.nowPlaying.Output)

	device.SampleRate = 192_000
	m.setState(&playback.State{Output: device})
	assert.Equal(t, device, m.view.nowPlaying.Output)

	m.setState(&playback.State{})
	assert.Equal(t, device, m.view.nowPlaying.Output, "a snapshot that names no device changes nothing")
}
