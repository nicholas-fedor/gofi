// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source/search"
)

// ClosedMsg tells the caller the view closed and ended its search, so the view under it can load
// what it shows.
type ClosedMsg struct{}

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

// ask returns the command that hands the caller a message asking it to do something.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command, which delivers msg.
func ask(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}
