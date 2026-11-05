// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source/search"
)

// backspace deletes the last character of the query.
//
// Returns:
//   - tea.Cmd: the debounce of the new query, or nil when the query is empty or becomes blank.
func (s *State) backspace() tea.Cmd {
	_, size := utf8.DecodeLastRuneInString(s.query)

	return s.setQuery(s.query[:len(s.query)-size])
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

// kindName names the kind of match a find asks for, which the search box shows after the scope.
//
// Returns:
//   - string: the kind, such as albums, or "" for a search of every kind.
func (s *State) kindName() string {
	if s.kind == media.KindAll {
		return ""
	}

	return s.kind.String()
}

// stop ends the search. It cancels the requests in flight and clears the query. So answers that
// arrive later are dropped and the view opens empty next time. The scope and a find's kind stay.
func (s *State) stop() {
	s.query = ""
	s.restart()
}
