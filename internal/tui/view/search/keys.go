// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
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

// backspace deletes the last character of the query.
//
// Returns:
//   - tea.Cmd: the debounce of the new query, or nil when the query is empty or becomes blank.
func (s *State) backspace() tea.Cmd {
	_, size := utf8.DecodeLastRuneInString(s.query)

	return s.setQuery(s.query[:len(s.query)-size])
}

// cycleScope moves the scope step places along the scopes: every source in search, then each
// source on its own. Then it restarts the search.
//
// Parameters:
//   - step: how far to move, 1 for the next scope and -1 for the previous one.
//
// Returns:
//   - tea.Cmd: the command that starts the search at once, or nil when there is no query.
func (s *State) cycleScope(step int) tea.Cmd {
	members := s.members()
	scopes := make([]string, 0, len(members)+1)

	scopes = append(scopes, "")
	for _, member := range members {
		scopes = append(scopes, member.Key)
	}

	at := max(slices.Index(scopes, s.scope), 0)
	next := ((at+step)%len(scopes) + len(scopes)) % len(scopes)

	return s.setScope(scopes[next])
}

// insert adds text, typed or pasted, to the end of the query.
//
// Parameters:
//   - text: the text to add.
//
// Returns:
//   - tea.Cmd: the debounce of the new query, or nil when the query stays blank.
func (s *State) insert(text string) tea.Cmd {
	return s.setQuery(s.query + text)
}

// kindName names the kind of match a find asks for, which the search box shows after the scope.
//
// Returns:
//   - string: the kind, such as albums, or "" for a search of every kind.
func (s *State) kindName() string {
	if s.kind == catalog.KindAll {
		return ""
	}

	return s.kind.String()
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
	case keymap.PrevSource, keymap.NextSource, keymap.SeeAll, keymap.AllSources:
		return s.scopeKey(key), true
	case keymap.Enter:
		return s.enter(), true
	case keymap.Add:
		return s.add(), true
	default:
		return nil, false
	}

	return nil, true
}

// scopeName names the scope for the search box, such as "all sources" or "attic".
//
// Returns:
//   - string: the name.
func (s *State) scopeName() string {
	if s.scope == "" {
		return allSourcesName
	}

	targets := search.Targets(s.members(), s.scope)
	if len(targets) == 0 {
		return s.scope
	}

	return targets[0].Name
}

// setQuery replaces the query and starts its debounce of 200 ms. The search starts when the
// debounce ends, unless the query changes again first.
//
// Parameters:
//   - query: the new query.
//
// Returns:
//   - tea.Cmd: the debounce, or nil when the query is unchanged or blank.
func (s *State) setQuery(query string) tea.Cmd {
	if query == s.query {
		return nil
	}

	s.query = query
	s.restart()

	if len(s.groups) == 0 {
		return nil
	}

	gen := s.gen

	return tea.Tick(debounce, func(time.Time) tea.Msg { return tickMsg{gen: gen} })
}

// setScope searches one source, or every source in search, and restarts the search without a
// debounce. A Name is kept as its source's Key, so the scope cycles on from that source.
//
// Parameters:
//   - scope: the Key or Name of the source to search, or "" for every source in search.
//
// Returns:
//   - tea.Cmd: the command that starts the search at once, or nil when there is no query.
func (s *State) setScope(scope string) tea.Cmd {
	s.scope = scope
	if targets := search.Targets(s.members(), scope); scope != "" && len(targets) == 1 {
		s.scope = targets[0].Key
	}

	s.restart()

	if len(s.groups) == 0 {
		return nil
	}

	gen := s.gen

	return func() tea.Msg { return tickMsg{gen: gen} }
}

// stop ends the search. It cancels the requests in flight and clears the query. So answers that
// arrive later are dropped and the view opens empty next time. The scope and a find's kind stay.
func (s *State) stop() {
	s.query = ""
	s.restart()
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
//   - tea.Cmd: the debounce of a changed query, or nil.
func (s *State) typeKey(key, text string) tea.Cmd {
	switch key {
	case keymap.Esc:
		s.Close()

		return nil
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
