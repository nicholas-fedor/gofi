// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Key handles the keys of the Now playing view:
//   - the view key opens it while it is closed, and the view key and esc close it while it shows.
//   - v switches between the details and the lyrics.
//   - on the lyrics page, the arrow and list keys scroll lyrics that are not synced.
//
// Every other key is left to the caller, which decides what reaches the model past the open view.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: unused, as the view types nothing.
//
// Returns:
//   - tea.Cmd: the lyrics' fetch, or nil.
//   - bool: whether the view took the key.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if !s.shown {
		s.shown = key == keymap.NowPlaying

		return s.fetch(), s.shown
	}

	switch key {
	case keymap.NowPlaying, keymap.Esc:
		s.shown = false

		return nil, true
	case keymap.ViewToggle:
		if s.page == pageLyrics {
			s.page = pageDetails

			return nil, true
		}

		s.page = pageLyrics

		return s.fetch(), true
	default:
		return nil, s.page == pageLyrics && s.scrollLyrics(key)
	}
}

// scrollLyrics moves lyrics that are not synced a row or a page, or to their top or their end,
// as far as the page has rows to show.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key is one that scrolls and the lyrics are not synced.
func (s *State) scrollLyrics(key string) bool {
	if s.words.lyrics.Synced || len(s.words.lyrics.Lines) == 0 {
		return false
	}

	inside := style.Inside(&s.area)
	page := lyricsPage(&inside)
	last := max(len(rowsOf(&s.words.lyrics, page.Width))-page.Height, 0)

	switch key {
	case keymap.Down, keymap.ListDown:
		s.words.scroll++
	case keymap.Up, keymap.ListUp:
		s.words.scroll--
	case keymap.PageDown:
		s.words.scroll += page.Height
	case keymap.PageUp:
		s.words.scroll -= page.Height
	case keymap.ListTop:
		s.words.scroll = 0
	case keymap.ListBottom:
		s.words.scroll = last
	default:
		return false
	}

	s.words.scroll = max(min(s.words.scroll, last), 0)

	return true
}
