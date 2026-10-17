// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// searchStatus is where one source's part of a search stands.
type searchStatus int

// searchGroup is one source's slot in the results of a search.
type searchGroup struct {
	// err is why the source gave no matches, for searchTimedOut and searchFailed.
	err error
	// source is the source the group shows.
	source search.Participant
	// results are the source's matches, for searchDone.
	results sources.Results
	// took is how long the source took to answer, for searchDone.
	took time.Duration
	// status is where the source's part of the search stands.
	status searchStatus
}

// searchState is the state of the Search view: the query, its scope, and each source's answer.
// One query is a generation. Each change of the query or the scope starts a new generation and
// cancels the last one, so the answers of an old query are dropped when they arrive.
type searchState struct {
	// derive returns a context for a new generation, derived from the context the state was
	// made with, and its cancel function.
	derive func() (context.Context, context.CancelFunc)
	// cancel ends the requests of the generation in flight, or is nil when none is.
	cancel context.CancelFunc
	// gone reports which tracks their source found cannot play, or is nil.
	gone goneFunc
	// query is the search text as typed.
	query string
	// scope is the Key of the one source to search, or "" for every source in search. A scope
	// that matches no source is kept as given and asks nothing.
	scope string
	// before is the scope a find replaced, which comes back as the find ends.
	before string
	// members are the sources a search can ask: Local first, then the rest by name.
	members []search.Participant
	// groups are the slots of the current query, in the order of members.
	groups []searchGroup
	// cursor is the result under the cursor.
	cursor searchPick
	// offset is the first line shown when the results scroll.
	offset int
	// rows is how many lines fit inside the panel, or 0 when not known yet.
	rows int
	// pending counts the sources of the current generation that have not answered yet.
	pending int
	// gen is the current generation.
	gen uint64
	// kind is the one kind of match a find asks for, or [search.KindAll] for a search of every
	// kind.
	kind search.Kind
}

// searchTickMsg starts the search of a generation, once typing has paused.
type searchTickMsg struct {
	// gen is the generation the tick belongs to.
	gen uint64
}

// searchAnswerMsg delivers one source's answer to the search of a generation.
type searchAnswerMsg struct {
	// key is the Key of the source that answered.
	key string
	// answer is the source's answer.
	answer search.Answer
	// gen is the generation the search belongs to.
	gen uint64
}

// Group statuses.
const (
	// searchSearching waits for the source's answer.
	searchSearching searchStatus = iota + 1
	// searchDone holds the source's matches.
	searchDone
	// searchTimedOut marks a source that did not answer within its timeout.
	searchTimedOut
	// searchFailed marks a source whose search failed.
	searchFailed
	// searchOut marks a source that is not in search, which a search of every source skips.
	searchOut
)

// Search timing and limits.
const (
	// searchDebounce is how long typing must pause before the search starts.
	searchDebounce = 200 * time.Millisecond
	// searchLimitAll is the most matches of each kind asked of each source when every source is
	// searched. The view shows fewer.
	searchLimitAll = 10
	// searchLimitOne is the most matches of each kind asked of the one source in scope.
	searchLimitOne = 50
	// allSources names the scope of a search of every source in search.
	allSources = "all sources"
)

// newSearchState returns an empty search of the sources in all. The contexts of its requests
// derive from ctx, so they end when ctx does.
//
// Parameters:
//   - ctx: the context every request derives from.
//   - all: the sources a search can ask, in any order.
//
// Returns:
//   - *searchState: the search, with no query and every source in scope.
func newSearchState(ctx context.Context, all []search.Participant) *searchState {
	members := slices.Clone(all)
	slices.SortStableFunc(members, compareParticipants)

	return &searchState{
		derive:  func() (context.Context, context.CancelFunc) { return context.WithCancel(ctx) },
		cancel:  nil,
		gone:    nil,
		query:   "",
		scope:   "",
		before:  "",
		kind:    search.KindAll,
		cursor:  searchPick{key: "", kind: 0, index: 0},
		members: members,
		groups:  nil,
		offset:  0,
		rows:    0,
		pending: 0,
		gen:     0,
	}
}

// answer stores one source's answer to the current query. Answers to an older query, and a
// second answer from the same source, are dropped.
//
// Parameters:
//   - msg: the answer.
func (s *searchState) answer(msg *searchAnswerMsg) {
	if msg.gen != s.gen {
		return
	}

	at := slices.IndexFunc(s.groups, func(group searchGroup) bool { return group.source.Key == msg.key })
	if at < 0 || s.groups[at].status != searchSearching {
		return
	}

	s.groups[at] = answered(s.groups[at].source, &msg.answer)

	s.pending--
	if s.pending == 0 {
		s.halt()
	}

	s.follow()
}

// halt ends the requests of the generation in flight, if any.
func (s *searchState) halt() {
	if s.cancel != nil {
		s.cancel()

		s.cancel = nil
	}

	s.pending = 0
}

// restart starts a new generation for the current query and scope: it cancels the last one,
// gives every source its slot and puts the cursor on the first result.
func (s *searchState) restart() {
	s.gen++
	s.halt()

	s.cursor = searchPick{key: "", kind: 0, index: 0}
	s.offset = 0
	s.groups = nil

	if strings.TrimSpace(s.query) == "" {
		return
	}

	asked := search.Targets(s.members, s.scope)

	members := s.members
	if s.scope != "" {
		members = asked
	}

	s.groups = make([]searchGroup, 0, len(members))
	for _, member := range members {
		status := searchOut
		if slices.ContainsFunc(asked, func(target search.Participant) bool { return target.Key == member.Key }) {
			status = searchSearching
		}

		s.groups = append(s.groups, searchGroup{
			err: nil, source: member, results: sources.Results{}, took: 0, status: status,
		})
	}
}

// tick starts the search of the current generation, once its debounce has passed. Each source
// in scope gets its own request, bounded by [search.DefaultTimeout], which a find narrows to its
// kind, and the requests share one context that the next generation cancels.
//
// Parameters:
//   - msg: the tick.
//
// Returns:
//   - []tea.Cmd: one command per source to ask, each delivering a searchAnswerMsg, or nil when
//     the tick belongs to an older generation.
func (s *searchState) tick(msg searchTickMsg) []tea.Cmd {
	if msg.gen != s.gen || s.cancel != nil {
		return nil
	}

	targets := search.Targets(s.members, s.scope)
	if len(targets) == 0 || len(s.groups) == 0 {
		return nil
	}

	ctx, cancel := s.derive()

	s.cancel = cancel
	s.pending = len(targets)

	limit := searchLimitAll
	if s.scope != "" {
		limit = searchLimitOne
	}

	cmds := make([]tea.Cmd, 0, len(targets))
	for _, target := range targets {
		target.Searcher = search.Narrow(target.Searcher, s.kind)
		cmds = append(cmds, askSource(ctx, target, s.query, limit, s.gen))
	}

	return cmds
}

// askSource returns a command that asks one source and delivers its answer. The command holds
// copies of everything it needs, so it can run on any goroutine.
//
// Parameters:
//   - ctx: the context of the generation.
//   - target: the source to ask.
//   - query: the search text.
//   - limit: the most matches of each kind.
//   - gen: the generation the answer belongs to.
//
// Returns:
//   - tea.Cmd: the command, which delivers a searchAnswerMsg.
func askSource(ctx context.Context, target search.Participant, query string, limit int, gen uint64) tea.Cmd {
	return func() tea.Msg {
		return searchAnswerMsg{
			key:    target.Key,
			answer: search.Ask(ctx, target.Searcher, query, limit, search.DefaultTimeout),
			gen:    gen,
		}
	}
}

// answered returns the group that shows a source's answer.
//
// Parameters:
//   - source: the source that answered.
//   - answer: its answer.
//
// Returns:
//   - searchGroup: the group, holding a copy of the matches.
func answered(source search.Participant, answer *search.Answer) searchGroup {
	group := searchGroup{err: answer.Err, source: source, results: sources.Results{}, took: answer.Took, status: 0}

	switch {
	case answer.Err == nil:
		group.status = searchDone
		group.results = sources.Results{
			Artists:   slices.Clone(answer.Results.Artists),
			Albums:    slices.Clone(answer.Results.Albums),
			Tracks:    slices.Clone(answer.Results.Tracks),
			Playlists: slices.Clone(answer.Results.Playlists),
		}
	case errors.Is(answer.Err, search.ErrTimedOut):
		group.status = searchTimedOut
	default:
		group.status = searchFailed
	}

	return group
}

// compareParticipants orders sources as the design does: Local first, then by name.
//
// Parameters:
//   - left: one source.
//   - right: the other source.
//
// Returns:
//   - int: a negative number when left comes first, a positive one when right does, and 0
//     otherwise.
func compareParticipants(left, right search.Participant) int {
	return cmp.Or(
		cmp.Compare(localRank(left), localRank(right)),
		strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)),
		strings.Compare(left.Key, right.Key),
	)
}

// localRank ranks Local before every other source.
//
// Parameters:
//   - member: the source.
//
// Returns:
//   - int: 0 for Local and 1 for any other source.
func localRank(member search.Participant) int {
	if member.Key == local.Name {
		return 0
	}

	return 1
}
