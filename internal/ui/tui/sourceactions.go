// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// landDetails takes in the details the cards show. Details that could not be read are logged,
// and the cards keep the ones they had.
//
// Parameters:
//   - msg: the details.
func (s *sourcesState) landDetails(msg *sourceDetailsMsg) {
	if msg.err != nil {
		s.log.Warn().Err(msg.err).Msg("could not read the source details")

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
//   - tea.Cmd: the command delivering a sourcesChangedMsg, or nil when the removal failed.
func (s *sourcesState) landRemoval(msg *sourceRemovedMsg) tea.Cmd {
	delete(s.busy, msg.key)

	if msg.err != nil {
		s.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not remove the source")

		return nil
	}

	switched := s.lineup.drop(msg.key)
	delete(s.details.servers, msg.key)
	delete(s.summaries, msg.key)
	delete(s.testing, msg.key)
	s.focused()

	return func() tea.Msg { return sourcesChangedMsg{switched: switched} }
}

// landSearch takes in the outcome of putting a source in search or leaving it out. A failed
// change is logged and keeps the source as it was.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command delivering a sourcesChangedMsg, or nil when the change failed.
func (s *sourcesState) landSearch(msg *sourceSearchMsg) tea.Cmd {
	delete(s.busy, msg.key)

	if msg.err != nil {
		s.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not change the source search")

		return nil
	}

	s.lineup.markInSearch(msg.key, msg.on)

	return func() tea.Msg { return sourcesChangedMsg{switched: false} }
}

// landTest takes in the outcome of testing a source and sets its status, as any other call to
// the source does, and keeps what a SoundCloud source's test read of its account for its card.
// The report carries the current generation, because a test belongs to no listing, so a source
// switch while it ran does not make it stale.
//
// Parameters:
//   - msg: the outcome.
func (s *sourcesState) landTest(msg *sourceTestedMsg) {
	delete(s.testing, msg.key)

	if msg.err != nil {
		s.log.Warn().Err(msg.err).Str("source", msg.key).Msg("source test failed")
	}

	if msg.err == nil && msg.summary != nil {
		s.summaries[msg.key] = *msg.summary
	}

	_, gen := s.lineup.generation()
	s.lineup.report(gen, msg.key, msg.err)
}

// press presses the button of the focused card at its right: Test tests the source, and Sign in
// asks the model for the source's sign-in flow, which a YouTube source of a Google account
// offers at all times, beside Test. The local files have no button.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a [signin.AgainMsg], or nil.
func (s *sourcesState) press() tea.Cmd {
	src, ok := s.focused()
	if !ok || src.Key == sources.LocalKey {
		return nil
	}

	if s.signsIn(&src) {
		return s.pressButton(signin.SignInCopy)
	}

	return s.test()
}

// pressButton presses a button of the focused card: Test tests the source, Sign in asks the model
// for the source's sign-in flow, Edit asks it for the source's edit dialog, and Remove opens the
// remove dialog. The local files' one button is Edit.
//
// Parameters:
//   - label: the button's label.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a [signin.AgainMsg] or an editSourceMsg, or nil.
func (s *sourcesState) pressButton(label string) tea.Cmd {
	src, ok := s.focused()
	if !ok {
		return nil
	}

	key := src.Key

	switch {
	case label == editButtonCopy:
		return func() tea.Msg { return editSourceMsg{key: key} }
	case src.Key == sources.LocalKey:
		return nil
	case label == signin.SignInCopy:
		return func() tea.Msg { return signin.AgainMsg{Key: key} }
	case label == dialog.RemoveCopy:
		s.ask()

		return nil
	default:
		return s.test()
	}
}

// remove removes the source the remove dialog asks about, and closes the dialog.
//
// Returns:
//   - tea.Cmd: the command that removes it and delivers a sourceRemovedMsg.
func (s *sourcesState) remove() tea.Cmd {
	key, admin := s.removing, s.admin

	s.removing = ""
	s.busy[key] = struct{}{}

	return s.run(func(ctx context.Context) tea.Msg {
		return sourceRemovedMsg{err: admin.Remove(ctx, key), key: key}
	})
}

// test checks the server of the focused card, as testKey does.
//
// Returns:
//   - tea.Cmd: the command that tests the server and delivers a sourceTestedMsg, or nil.
func (s *sourcesState) test() tea.Cmd {
	src, ok := s.focused()
	if !ok {
		return nil
	}

	return s.testKey(src.Key)
}

// testKey checks the server with key with the server built for it, so it sends one request and
// reads no credentials. A server that could not be built has nothing to check, and its test
// gives back the reason it could not be built. The local files are not tested, a source already
// being tested is not tested twice, and a source with neither a server to check nor a reason,
// or one the sources do not hold, is not tested at all.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command that tests the server and delivers a sourceTestedMsg, or nil.
func (s *sourcesState) testKey(key string) tea.Cmd {
	src, ok := s.lineup.byKey(key)
	if !ok || src.Key == sources.LocalKey {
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

	return s.run(func(ctx context.Context) tea.Msg {
		switch {
		case !live:
			return sourceTestedMsg{err: built, summary: nil, key: key}
		case summarizes:
			summary, err := account.Summary(ctx)

			return sourceTestedMsg{err: err, summary: &summary, key: key}
		default:
			_, err := server.Describe(ctx)

			return sourceTestedMsg{err: err, summary: nil, key: key}
		}
	})
}

// toggle puts the focused source in search, or leaves it out, unless a change of it is in
// flight.
//
// Returns:
//   - tea.Cmd: the command that records the change and delivers a sourceSearchMsg, or nil.
func (s *sourcesState) toggle() tea.Cmd {
	src, ok := s.focused()
	if !ok {
		return nil
	}

	return s.toggleKey(src.Key)
}

// toggleKey puts the source with key in search, or leaves it out, unless a change of it is in
// flight, as the Sources view's i and the Settings view's Sources section do.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command that records the change and delivers a sourceSearchMsg, or nil for a
//     source the sources do not hold.
func (s *sourcesState) toggleKey(key string) tea.Cmd {
	src, ok := s.lineup.byKey(key)
	if !ok {
		return nil
	}

	if _, busy := s.busy[src.Key]; busy {
		return nil
	}

	s.busy[src.Key] = struct{}{}

	on, admin := !src.InSearch, s.admin

	return s.run(func(ctx context.Context) tea.Msg {
		return sourceSearchMsg{err: admin.SetInSearch(ctx, key, on), key: key, on: on}
	})
}
