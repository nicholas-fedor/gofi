// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Keys that change the scope of the results.
const (
	// seeAllKey scopes a search of every source to the source of the group under the cursor, as
	// the group's see all › offers. The arrow points the way the › does.
	seeAllKey = keymap.Right
	// allSourcesKey scopes a search of one source back to every source in search.
	allSourcesKey = keymap.Left
	// addKey adds the result under the cursor to the queue.
	addKey = "a"
)

// Key handles a key press while the view shows. While the input has focus, it takes every key.
// Printable keys and backspace edit the query. Down, tab and enter move the focus to the results
// once there is a row to select. Esc closes the view. While the results have focus, it takes the
// keys of the keymap board's Search entry, the movement keys and the scope keys. Esc, the search
// key and up on the first row move the focus back to the input. Enter and a play or add the
// result under the cursor.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view handled the key. The caller handles the rest, such as the favorite
//     and playback keys, while the results have focus.
func (s *State) Key(key, text string) (tea.Cmd, bool) {
	if s.typing {
		return s.typeKey(key, text), true
	}

	return s.resultKey(key)
}

// Paste puts pasted text, on one line, at the end of the query while the input has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the debounce of the new query, or nil.
//   - bool: whether the input took the text, which it does only while the view shows with the
//     input in focus.
func (s *State) Paste(text string) (tea.Cmd, bool) {
	if !s.Typing() {
		return nil, false
	}

	return s.insert(form.OneLine(text)), true
}

// atTop reports whether the cursor is on the first row of the results, or there is no row, so
// that up leaves the results for the input.
//
// Returns:
//   - bool: whether no row is above the cursor.
func (s *State) atTop() bool {
	lines, at := s.frame(s.rows)
	items := itemLines(lines)

	return len(items) == 0 || at == items[0]
}

// resultKey handles a key press while the search results have focus.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key is one of the results'.
func (s *State) resultKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Esc, keymap.Search:
		s.typing = true
	case keymap.Up, keymap.ListUp:
		if s.atTop() {
			s.typing = true
		} else {
			s.move(key)
		}
	case keymap.Down, keymap.ListDown, keymap.PageUp, keymap.PageDown, keymap.Home, keymap.End, keymap.ListTop,
		keymap.ListBottom:
		s.move(key)
	case keymap.NextFocus:
		s.nextGroup()
	case keymap.PrevSource, keymap.NextSource, seeAllKey, allSourcesKey:
		return s.scopeKey(key), true
	case keymap.Enter:
		return s.enter(), true
	case addKey:
		return s.add(), true
	default:
		return nil, false
	}

	return nil, true
}

// typeKey handles a key press while the search input has focus. Printable keys and backspace
// edit the query. Down, tab and enter move focus to the results once there is a row to select.
// Esc closes the view.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the debounce of a changed query, the message that the view closed, or nil.
func (s *State) typeKey(key, text string) tea.Cmd {
	switch key {
	case keymap.Esc:
		s.Close()

		return ask(ClosedMsg{})
	case keymap.Backspace:
		return s.backspace()
	case keymap.Down, keymap.NextFocus, keymap.Enter:
		_, ok := s.selected()

		s.typing = !ok

		return nil
	case keymap.Space:
		return s.insert(" ")
	default:
		return s.insert(text)
	}
}
