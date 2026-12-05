// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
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

// TestPageKey covers v switching between the details and the lyrics, and the page staying while
// the view closes and opens again.
func TestPageKey(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	asked := 0
	s := lyricsPart(t, &st, nil, &asked)

	_, taken := s.Key(keymap.ViewToggle, "")
	require.True(t, taken)
	assert.Equal(t, pageLyrics, s.page)

	_, _ = s.Key(keymap.NowPlaying, "")
	_, _ = s.Key(keymap.NowPlaying, "")
	assert.Equal(t, pageLyrics, s.page, "the page stays for the session")

	cmd, taken := s.Key(keymap.ViewToggle, "")
	require.True(t, taken)
	assert.Nil(t, cmd)
	assert.Equal(t, pageDetails, s.page)
}

// TestScrollKeys covers the keys that scroll lyrics that are not synced: a row, a page, the top
// and the end, never past either end. Synced lyrics, the details page and other keys take none.
func TestScrollKeys(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	asked := 0
	s := lyricsPart(t, &st, nil, &asked)
	_ = s.Resize(layout.Rect{Col: 0, Row: 0, Width: 96, Height: 28})
	_, _ = s.Key(keymap.ViewToggle, "")

	s.words.lyrics = plainLyrics(40)
	page := lyricsPage(new(style.Inside(&s.area)))
	last := 40 - page.Height

	steps := []struct {
		// key is the key press.
		key string
		// want is the scroll after it.
		want int
	}{
		{key: keymap.Up, want: 0},
		{key: keymap.Down, want: 1},
		{key: keymap.ListDown, want: 2},
		{key: keymap.ListUp, want: 1},
		{key: keymap.PageDown, want: 1 + page.Height},
		{key: keymap.ListBottom, want: last},
		{key: keymap.PageDown, want: last},
		{key: keymap.PageUp, want: last - page.Height},
		{key: keymap.ListTop, want: 0},
	}

	for _, step := range steps {
		_, taken := s.Key(step.key, "")
		require.True(t, taken, step.key)
		assert.Equal(t, step.want, s.words.scroll, step.key)
	}

	_, taken := s.Key(keymap.Enter, "")
	assert.False(t, taken, "enter scrolls nothing")

	s.words.lyrics = designtest.BoardLyrics()
	_, taken = s.Key(keymap.Down, "")
	assert.False(t, taken, "synced lyrics follow the song")

	s.words.lyrics = plainLyrics(40)
	s.page = pageDetails
	_, taken = s.Key(keymap.Down, "")
	assert.False(t, taken, "the details page scrolls nothing")
}
