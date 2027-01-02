// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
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

// chosenMsg is an entry chosen from the context menu of a result. The answers of other sources can
// move the cursor off that result while the menu is open, so the message has the result's command.
type chosenMsg struct {
	// run plays or queues the result, or is nil for a track that does not play in full.
	run tea.Cmd
}

// Find starts a find, which is an empty search of one source for one kind of match.
//
// The scope of the search before the find is kept, and comes back as the find ends. A find started
// while another holds its results keeps the scope from before the first.
//
// Parameters:
//   - scope: the Key of the source to search.
//   - kind: the kind of match to ask for.
func (s *State) Find(scope string, kind catalog.Kind) {
	if s.kind == catalog.KindAll {
		s.before = s.list.Scope()
	}

	s.kind, s.query = kind, ""
	s.restart(scope)
}

// Update handles the messages of the Search view, which are the debounce ticks, the answers, text
// pasted while its input has the focus, and an entry chosen from a result's context menu.
//
// All but the paste arrive whether the view shows or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the requests a tick starts, what the chosen entry does, or nil.
//   - bool: whether the message was the Search view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tickMsg:
		return tea.Batch(s.tick(msg)...), true
	case answerMsg:
		s.land(&msg)

		return nil, true
	case tea.PasteMsg:
		return s.paste(msg.Content)
	case chosenMsg:
		return msg.run, true
	default:
		return nil, false
	}
}

// answer stores one source's answer to the current query. Answers to an older query, and a second
// answer from the same source, are dropped.
//
// Parameters:
//   - msg: the answer.
func (s *State) answer(msg *answerMsg) {
	if msg.gen != s.gen || !s.list.Answer(msg.key, &msg.answer) {
		return
	}

	s.pending--
	if s.pending == 0 {
		s.halt()
	}
}

// endFind ends a find, which returns the search to every kind of match.
//
// The search goes back to the scope it had before the find. A search that is no find keeps its
// scope.
//
// Returns:
//   - string: the scope the search keeps, which its next restart takes.
func (s *State) endFind() string {
	if s.kind == catalog.KindAll {
		return s.list.Scope()
	}

	scope := s.before

	s.kind, s.before = catalog.KindAll, ""

	return scope
}

// halt ends the requests of the generation in flight, if any.
func (s *State) halt() {
	if s.cancel != nil {
		s.cancel()

		s.cancel = nil
	}

	s.pending = 0
}

// land takes in one source's answer to the current query, and drops one to an older query. An
// answer to the current query sets the source's status in the lineup when the answer tells whether
// the source is up.
//
// Parameters:
//   - msg: the answer.
func (s *State) land(msg *answerMsg) {
	if msg.gen != s.gen {
		return
	}

	if msg.answer.ReportsStatus() {
		// The report is made under the lineup's generation, because the search's generations are
		// its own.
		_, gen := s.deps.Lineup.Generation()
		s.deps.Lineup.Report(gen, msg.key, msg.answer.Err)
	}

	s.answer(msg)
}

// restart starts a new generation for the current query in scope and cancels the last one.
//
// The results give every source in scope its slot, or none for a blank query, and put the cursor on
// the first result.
//
// Parameters:
//   - scope: the Key of the one source to search, or "" for every source in search.
func (s *State) restart(scope string) {
	s.gen++
	s.halt()

	if strings.TrimSpace(s.query) == "" {
		s.list.Restart(scope, nil, nil)

		return
	}

	members := s.members()
	asked := search.Targets(members, scope)

	if scope != "" {
		members = asked
	}

	s.list.Restart(scope, members, asked)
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

	scope := s.list.Scope()

	targets := search.Targets(s.members(), scope)
	if len(targets) == 0 || len(s.list.Groups()) == 0 {
		return nil
	}

	ctx, cancel := s.derive()

	s.cancel = cancel
	s.pending = len(targets)

	limit := search.Limit(scope)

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
