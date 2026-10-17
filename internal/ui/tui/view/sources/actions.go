// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// describer checks a server and names the software it runs, as the searcher of a connected
// server does.
type describer interface {
	// Describe checks the server and returns the software it runs, such as navidrome, or "".
	Describe(ctx context.Context) (string, error)
}

// Test checks the server with key with the server built for it, so it sends one request and
// reads no credentials. A server that could not be built has nothing to check, and its test
// gives back the reason it could not be built. The local files are not tested, a source already
// being tested is not tested twice, and a source with neither a server to check nor a reason,
// or one the sources do not hold, is not tested at all.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command that tests the server and delivers a testedMsg, or nil.
func (s *State) Test(key string) tea.Cmd {
	src, ok := s.byKey(key)
	if !ok || src.Local {
		return nil
	}

	if _, running := s.testing[src.Key]; running {
		return nil
	}

	built := src.Err

	server, live := src.Searcher.(describer)
	if !live && built == nil {
		return nil
	}

	s.testing[key] = struct{}{}

	account, summarizes := src.Searcher.(summarizer)

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		switch {
		case !live:
			return testedMsg{err: built, summary: nil, key: key}
		case summarizes:
			summary, err := account.Summary(ctx)

			return testedMsg{err: err, summary: &summary, key: key}
		default:
			_, err := server.Describe(ctx)

			return testedMsg{err: err, summary: nil, key: key}
		}
	})
}

// ToggleSearch puts the source with key in search, or leaves it out, unless a change of it is in
// flight, as the Sources view's i and the Settings view's Sources section do.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command that records the change and delivers a [SearchMsg], or nil for a
//     source the sources do not hold.
func (s *State) ToggleSearch(key string) tea.Cmd {
	src, ok := s.byKey(key)
	if !ok {
		return nil
	}

	if _, busy := s.busy[src.Key]; busy {
		return nil
	}

	s.busy[src.Key] = struct{}{}

	on, admin := !src.InSearch, s.deps.Admin

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		return SearchMsg{Err: admin.SetInSearch(ctx, key, on), Key: key, On: on}
	})
}

// landDetails takes in the details the cards show. Details that could not be read are logged,
// and the cards keep the ones they had.
//
// Parameters:
//   - msg: the details.
func (s *State) landDetails(msg *detailsMsg) {
	if msg.err != nil {
		s.deps.Log.Warn().Err(msg.err).Msg("could not read the source details")

		return
	}

	s.details = msg.details
}

// landRemoval takes in the outcome of removing a source. A removed source leaves the list and
// the cards. A failed removal is logged and keeps the source.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command delivering a [ChangedMsg], or nil when the removal failed.
func (s *State) landRemoval(msg *removedMsg) tea.Cmd {
	delete(s.busy, msg.key)

	if msg.err != nil {
		s.deps.Log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not remove the source")

		return nil
	}

	switched := s.deps.Lineup.Drop(msg.key)
	delete(s.details.servers, msg.key)
	delete(s.summaries, msg.key)
	delete(s.testing, msg.key)
	s.Focused()

	return ask(ChangedMsg{Switched: switched})
}

// landSearch takes in the outcome of putting a source in search or leaving it out. A failed
// change is logged and keeps the source as it was.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command delivering a [ChangedMsg], or nil when the change failed.
func (s *State) landSearch(msg *SearchMsg) tea.Cmd {
	delete(s.busy, msg.Key)

	if msg.Err != nil {
		s.deps.Log.Warn().Err(msg.Err).Str("source", msg.Key).Msg("could not change the source search")

		return nil
	}

	s.deps.Lineup.MarkInSearch(msg.Key, msg.On)

	return ask(ChangedMsg{Switched: false})
}

// landTest takes in the outcome of testing a source and sets its status, as any other call to
// the source does, and keeps what a SoundCloud source's test read of its account for its card.
// The report counts in the current generation, because a test belongs to no listing, so a
// source switch while it ran does not make it stale.
//
// Parameters:
//   - msg: the outcome.
func (s *State) landTest(msg *testedMsg) {
	delete(s.testing, msg.key)

	if msg.err != nil {
		s.deps.Log.Warn().Err(msg.err).Str("source", msg.key).Msg("source test failed")
	}

	if msg.err == nil && msg.summary != nil {
		s.summaries[msg.key] = *msg.summary
	}

	s.deps.Lineup.Report(msg.key, msg.err)
}

// press presses the button of the focused card at its right: Test tests the source, and Sign in
// asks the caller for the source's sign-in flow, which a YouTube source of a Google account
// offers at all times, beside Test. The local files have no button.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a [signin.AgainMsg], or nil.
func (s *State) press() tea.Cmd {
	src, ok := s.Focused()
	if !ok || src.Local {
		return nil
	}

	if s.signsIn(&src) {
		return s.pressButton(signin.SignInCopy)
	}

	return s.testFocused()
}

// pressButton presses a button of the focused card: Test tests the source, Sign in asks the caller
// for the source's sign-in flow, Edit asks it for the source's edit dialog, and Remove opens the
// remove dialog. The local files' one button is Edit.
//
// Parameters:
//   - label: the button's label.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a [signin.AgainMsg] or an [EditAskMsg], or nil.
func (s *State) pressButton(label string) tea.Cmd {
	src, ok := s.Focused()
	if !ok {
		return nil
	}

	key := src.Key

	switch {
	case label == editButtonCopy:
		return ask(EditAskMsg{Key: key})
	case src.Local:
		return nil
	case label == signin.SignInCopy:
		return ask(signin.AgainMsg{Key: key})
	case label == dialog.RemoveCopy:
		s.ask()

		return nil
	default:
		return s.testFocused()
	}
}

// testFocused checks the server of the focused card, as Test does.
//
// Returns:
//   - tea.Cmd: the command that tests the server and delivers a testedMsg, or nil.
func (s *State) testFocused() tea.Cmd {
	src, ok := s.Focused()
	if !ok {
		return nil
	}

	return s.Test(src.Key)
}

// toggle puts the focused source in search, or leaves it out, unless a change of it is in
// flight.
//
// Returns:
//   - tea.Cmd: the command that records the change and delivers a [SearchMsg], or nil.
func (s *State) toggle() tea.Cmd {
	src, ok := s.Focused()
	if !ok {
		return nil
	}

	return s.ToggleSearch(src.Key)
}
