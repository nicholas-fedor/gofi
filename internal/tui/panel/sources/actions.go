// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ToggleSearch puts the source with key in search or leaves it out, unless a change of it is in
// flight. The Sources view's "i" key and the Settings view's Sources section toggle a source this
// way.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command that records the change and delivers a [view.SourceSearchMsg], or nil
//     when no source has the key.
func (s *State) ToggleSearch(key string) tea.Cmd {
	src, ok := s.byKey(key)
	if !ok {
		return nil
	}

	if _, busy := s.busy[src.Key]; busy {
		return nil
	}

	s.busy[src.Key] = struct{}{}

	on, accts := !src.InSearch, s.deps.Accounts

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		return view.SourceSearchMsg{Err: accts.SetInSearch(ctx, key, on), Key: key, On: on}
	})
}

// account returns a source as the account dialog shows it, with the address and user its card
// shows.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - ask.Source: the source's account.
func (s *State) account(src *sourcecard.Source) ask.Source {
	details := s.details.servers[src.Key]

	return ask.Source{Key: src.Key, Name: src.Name, URL: details.URL, User: details.User, Method: details.Method}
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

// landRemoval takes in the outcome of removing a source. A removed source leaves the list and the
// cards, and a failed removal is logged and keeps the source.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command delivering a [view.SourcesChangedMsg], or nil when the removal failed.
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
	s.focusedSource()

	return ask.Ask(view.SourcesChangedMsg{Switched: switched})
}

// landSearch takes in the outcome of putting a source in search or leaving it out. A failed
// change is logged and keeps the source as it was.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command delivering a [view.SourcesChangedMsg], or nil when the change failed.
func (s *State) landSearch(msg *view.SourceSearchMsg) tea.Cmd {
	delete(s.busy, msg.Key)

	if msg.Err != nil {
		s.deps.Log.Warn().Err(msg.Err).Str("source", msg.Key).Msg("could not change the source search")

		return nil
	}

	s.deps.Lineup.MarkInSearch(msg.Key, msg.On)

	return ask.Ask(view.SourcesChangedMsg{Switched: false})
}

// landTest takes in the outcome of testing a source and sets its status.
//
// It keeps what a SoundCloud source's test read of its account for its card. The report counts in
// the current generation, because a test belongs to no listing. A source switch while the test ran
// does not make the report stale.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the look at yt-dlp, which the test of a YouTube source may have run, or nil.
func (s *State) landTest(msg *testedMsg) tea.Cmd {
	delete(s.testing, msg.key)

	log := s.deps.Log.With().Str("source", msg.key).Logger()

	switch {
	case msg.err != nil:
		log.Warn().Err(msg.err).Msg("source test failed")
	case msg.tested.Limits != nil:
		log.Warn().Err(msg.tested.Limits).Msg("source test passed with limits")
	default:
		// The source works in full.
	}

	if msg.err == nil {
		s.summaries[msg.key] = msg.tested
	}

	s.deps.Lineup.Noted(msg.key, msg.err)

	if src, ok := s.byKey(msg.key); !ok || src.Kind != accounts.KindYouTube {
		return nil
	}

	return s.probeYtdlp()
}

// press presses the button of the focused card at its right.
//
// Test tests the source, and Sign in asks the caller for the source's sign-in flow. A YouTube
// source of a Google account offers Sign in at all times, beside Test. The local files have no
// button.
//
// Returns:
//   - tea.Cmd: the test, the ask for the source's sign-in, or nil.
func (s *State) press() tea.Cmd {
	src, ok := s.focusedSource()
	if !ok || src.Local {
		return nil
	}

	if s.signsIn(&src) {
		return s.pressButton(caption.SignInCopy)
	}

	return s.testFocused()
}

// pressButton presses a button of the focused card:
//   - Test tests the source.
//   - Sign in asks the caller for the source's sign-in flow.
//   - Edit asks the caller for the source's edit dialog.
//   - Remove opens the remove dialog.
//
// The local files' one button is Edit.
//
// Parameters:
//   - label: the button's label.
//
// Returns:
//   - tea.Cmd: the test, the ask for the source's sign-in or edit, or nil.
func (s *State) pressButton(label string) tea.Cmd {
	src, ok := s.focusedSource()
	if !ok {
		return nil
	}

	key := src.Key

	switch {
	case label == editButtonCopy && src.Local:
		return ask.Ask(view.OpenSettingsMsg{Section: view.SettingsLibrary})
	case label == editButtonCopy:
		return ask.Ask(ask.EditSourceMsg{Kind: src.Kind, Source: s.account(&src)})
	case src.Local:
		return nil
	case label == caption.SignInCopy:
		return s.signIn(key)
	case label == box.RemoveCopy:
		s.ask()

		return nil
	default:
		return s.testFocused()
	}
}

// signIn asks for the sign-in to a source again.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the ask, or nil when the view lists no source with key.
func (s *State) signIn(key string) tea.Cmd {
	for _, src := range s.Sources() {
		if src.Key == key {
			return ask.Ask(ask.SignInSourceMsg{Kind: src.Kind, Source: s.account(&src)})
		}
	}

	return nil
}

// test checks the server with key with the server built for it, so it sends one request and reads
// no credentials.
//
// A server that could not be built has nothing to check, and its test gives back the reason it
// could not be built. test leaves these alone:
//   - the local files.
//   - a source already being tested is not tested twice.
//   - a source with neither a server to check nor a reason.
//   - a key that no source has.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command that tests the server and delivers a testedMsg, or nil.
func (s *State) test(key string) tea.Cmd {
	src, ok := s.byKey(key)
	if !ok || src.Local {
		return nil
	}

	if _, running := s.testing[src.Key]; running {
		return nil
	}

	built, test := src.Err, src.Test
	if test == nil && built == nil {
		return nil
	}

	s.testing[key] = struct{}{}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		if test == nil {
			nothing := source.Tested{Limits: nil, User: "", Playlists: 0, Counted: false}

			return testedMsg{err: built, tested: nothing, key: key}
		}

		tested, err := test(ctx)

		return testedMsg{err: err, tested: tested, key: key}
	})
}

// testFocused checks the server of the focused card.
//
// Returns:
//   - tea.Cmd: the command that tests the server and delivers a testedMsg, or nil.
func (s *State) testFocused() tea.Cmd {
	src, ok := s.focusedSource()
	if !ok {
		return nil
	}

	return s.test(src.Key)
}

// toggle puts the focused source in search or leaves it out, unless a change of it is in flight.
//
// Returns:
//   - tea.Cmd: the command that records the change and delivers a [view.SourceSearchMsg], or nil.
func (s *State) toggle() tea.Cmd {
	src, ok := s.focusedSource()
	if !ok {
		return nil
	}

	return s.ToggleSearch(src.Key)
}
