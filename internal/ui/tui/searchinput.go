// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// backspace deletes the last character of the query.
//
// Returns:
//   - tea.Cmd: the debounce of the new query, or nil when the query is empty or becomes blank.
func (s *searchState) backspace() tea.Cmd {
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
func (s *searchState) insert(text string) tea.Cmd {
	return s.setQuery(s.query + text)
}

// setQuery replaces the query and starts its debounce. The search starts when the debounce's
// searchTickMsg reaches tick, unless the query changes again first.
//
// Parameters:
//   - query: the new query.
//
// Returns:
//   - tea.Cmd: the debounce, or nil when the query is unchanged or blank.
func (s *searchState) setQuery(query string) tea.Cmd {
	if query == s.query {
		return nil
	}

	s.query = query
	s.restart()

	if len(s.groups) == 0 {
		return nil
	}

	gen := s.gen

	return tea.Tick(searchDebounce, func(time.Time) tea.Msg { return searchTickMsg{gen: gen} })
}

// setScope searches one source, or every source in search, and restarts the search without a
// debounce. A Name is kept as its source's Key, so the scope cycles on from that source.
//
// Parameters:
//   - scope: the Key or Name of the source to search, or "" for every source in search.
//
// Returns:
//   - tea.Cmd: the command that starts the search at once, or nil when there is no query.
func (s *searchState) setScope(scope string) tea.Cmd {
	s.scope = scope
	if targets := search.Targets(s.members, scope); scope != "" && len(targets) == 1 {
		s.scope = targets[0].Key
	}

	s.restart()

	if len(s.groups) == 0 {
		return nil
	}

	gen := s.gen

	return func() tea.Msg { return searchTickMsg{gen: gen} }
}

// cycleScope moves the scope step places along every source in search, then each source on
// its own, and restarts the search.
//
// Parameters:
//   - step: how far to move, 1 for the next scope and -1 for the previous one.
//
// Returns:
//   - tea.Cmd: the command that starts the search at once, or nil when there is no query.
func (s *searchState) cycleScope(step int) tea.Cmd {
	scopes := make([]string, 0, len(s.members)+1)

	scopes = append(scopes, "")
	for _, member := range s.members {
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
func (s *searchState) scopeName() string {
	if s.scope == "" {
		return allSources
	}

	targets := search.Targets(s.members, s.scope)
	if len(targets) == 0 {
		return s.scope
	}

	return targets[0].Name
}

// kindName names the kind of match a find asks for, which the search box shows after the scope.
//
// Returns:
//   - string: the kind, such as albums, or "" for a search of every kind.
func (s *searchState) kindName() string {
	if s.kind == search.KindAll {
		return ""
	}

	return s.kind.String()
}

// stop ends the search: it cancels the requests in flight and clears the query, so answers that
// arrive later are dropped and the view opens empty next time. The scope and a find's kind stay.
func (s *searchState) stop() {
	s.query = ""
	s.restart()
}
