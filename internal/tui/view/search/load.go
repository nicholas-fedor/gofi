// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
)

// tickMsg starts the search of a generation, once typing has paused.
type tickMsg struct {
	// gen is the generation the tick belongs to.
	gen uint64
}

// answerMsg delivers one source's answer to the search of a generation.
type answerMsg struct {
	// key is the Key of the source that answered.
	key string
	// answer is the source's answer.
	answer search.Answer
	// gen is the generation the search belongs to.
	gen uint64
}

// Find starts a find: an empty search scoped to one source that asks it for one kind of match.
// The scope of the search before the find is kept, and comes back as the find ends. A find
// started while another holds its results keeps the scope from before the first.
//
// Parameters:
//   - scope: the Key of the source to search.
//   - kind: the kind of match to ask for.
func (s *State) Find(scope string, kind catalog.Kind) {
	if s.kind == catalog.KindAll {
		s.before = s.scope
	}

	s.scope, s.kind, s.query = scope, kind, ""
	s.restart()
}

// Update handles the messages of the Search view: the debounce ticks and the answers, which
// arrive whether the view shows or not, and text pasted while its input has the focus.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the requests a tick starts, or nil.
//   - bool: whether the message was the Search view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tickMsg:
		return tea.Batch(s.tick(msg)...), true
	case answerMsg:
		s.land(&msg)

		return nil, true
	case tea.PasteMsg:
		return s.Paste(msg.Content)
	default:
		return nil, false
	}
}

// answer stores one source's answer to the current query. Answers to an older query, and a
// second answer from the same source, are dropped.
//
// Parameters:
//   - msg: the answer.
func (s *State) answer(msg *answerMsg) {
	if msg.gen != s.gen {
		return
	}

	at := slices.IndexFunc(s.groups, func(group sourceGroup) bool { return group.source.Key == msg.key })
	if at < 0 || s.groups[at].status != statusSearching {
		return
	}

	s.groups[at] = answered(s.groups[at].source, &msg.answer)

	s.pending--
	if s.pending == 0 {
		s.halt()
	}

	s.follow()
}

// endFind ends a find: the search asks for every kind again, in the scope it had before the
// find. A search that is no find stays as it is.
func (s *State) endFind() {
	if s.kind == catalog.KindAll {
		return
	}

	s.scope, s.kind, s.before = s.before, catalog.KindAll, ""
}

// halt ends the requests of the generation in flight, if any.
func (s *State) halt() {
	if s.cancel != nil {
		s.cancel()

		s.cancel = nil
	}

	s.pending = 0
}

// land takes in one source's answer to the search. An answer to the current query sets the
// source's status in the lineup, as a page of albums does. A canceled search says nothing about
// the source, and neither does one that ran out of time. A slow source may still be up, so after
// a timeout the status stays as it was. Answers to an older
// query are dropped.
//
// Parameters:
//   - msg: the answer.
func (s *State) land(msg *answerMsg) {
	if msg.gen != s.gen {
		return
	}

	err := msg.answer.Err
	if !errors.Is(err, context.Canceled) {
		if !errors.Is(err, search.ErrTimedOut) {
			// The search has its own generations, so the report carries the lineup's.
			_, gen := s.deps.Lineup.Generation()
			s.deps.Lineup.Report(gen, msg.key, err)
		}
	}

	s.answer(msg)
}

// restart starts a new generation for the current query and scope. It cancels the last one and
// gives every source its slot. It puts the cursor on the first result.
func (s *State) restart() {
	s.gen++
	s.halt()

	s.cursor = rowKey{key: "", kind: 0, index: 0}
	s.offset = 0
	s.groups = nil

	if strings.TrimSpace(s.query) == "" {
		return
	}

	members := s.members()
	asked := search.Targets(members, s.scope)

	if s.scope != "" {
		members = asked
	}

	s.groups = make([]sourceGroup, 0, len(members))
	for _, member := range members {
		status := statusOut
		if slices.ContainsFunc(asked, func(target search.Participant) bool { return target.Key == member.Key }) {
			status = statusSearching
		}

		s.groups = append(s.groups, sourceGroup{
			err: nil, source: member, results: catalog.Results{}, took: 0, status: status,
		})
	}
}

// tick starts the search of the current generation, once its 200 ms debounce has passed. Each
// source in scope gets its own request through the asker, which a find narrows to its kind. The
// requests share one context that the next generation cancels.
//
// Parameters:
//   - msg: the tick.
//
// Returns:
//   - []tea.Cmd: one command per source to ask, in the order of the members, each delivering an
//     answerMsg, or nil when the tick belongs to an older generation.
func (s *State) tick(msg tickMsg) []tea.Cmd {
	if msg.gen != s.gen || s.cancel != nil {
		return nil
	}

	targets := search.Targets(s.members(), s.scope)
	if len(targets) == 0 || len(s.groups) == 0 {
		return nil
	}

	ctx, cancel := s.derive()

	s.cancel = cancel
	s.pending = len(targets)

	limit := limitAll
	if s.scope != "" {
		limit = limitOne
	}

	cmds := make([]tea.Cmd, 0, len(targets))
	for _, target := range targets {
		cmds = append(cmds, askSource(ctx, s.deps.Asker, target, s.query, s.kind, limit, s.gen))
	}

	return cmds
}

// askSource returns a command that asks one source and delivers its answer. The command holds
// copies of everything it needs, so it can run on any goroutine.
//
// Parameters:
//   - ctx: the context of the generation.
//   - asker: asks the source, or is nil to ask its searcher within the default timeout.
//   - target: the source to ask.
//   - query: the search text.
//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
//   - limit: the most matches of each kind.
//   - gen: the generation the answer belongs to.
//
// Returns:
//   - tea.Cmd: the command, which delivers an answerMsg.
func askSource(
	ctx context.Context, asker Asker, target search.Participant, query string, kind catalog.Kind, limit int,
	gen uint64,
) tea.Cmd {
	return func() tea.Msg {
		if asker == nil {
			return answerMsg{
				key: target.Key, answer: search.Ask(ctx, target.Searcher, query, kind, limit, search.DefaultTimeout),
				gen: gen,
			}
		}

		return answerMsg{key: target.Key, answer: asker.Ask(ctx, target, query, kind, limit), gen: gen}
	}
}

// answered returns the group that shows a source's answer.
//
// Parameters:
//   - source: the source that answered.
//   - answer: its answer.
//
// Returns:
//   - sourceGroup: the group, holding a copy of the matches.
func answered(source search.Participant, answer *search.Answer) sourceGroup {
	group := sourceGroup{err: answer.Err, source: source, results: catalog.Results{}, took: answer.Took, status: 0}

	switch {
	case answer.Err == nil:
		group.status = statusDone
		group.results = catalog.Results{
			Artists:   slices.Clone(answer.Results.Artists),
			Albums:    slices.Clone(answer.Results.Albums),
			Tracks:    slices.Clone(answer.Results.Tracks),
			Playlists: slices.Clone(answer.Results.Playlists),
		}
	case errors.Is(answer.Err, search.ErrTimedOut):
		group.status = statusTimedOut
	default:
		group.status = statusFailed
	}

	return group
}
