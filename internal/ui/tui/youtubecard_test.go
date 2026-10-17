// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// youtubeSourcesBoard returns the Sources view the YouTube card board shows: the Sources board
// with the YouTube source of nick's Google account after Plex, connected and counting its 14
// playlists, and Navidrome focused.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesState: the view.
func youtubeSourcesBoard(t *testing.T) *sourcesState {
	t.Helper()

	s := boardSources(t)
	s.lineup.add(Source{
		Browser: nil, Searcher: &testedServer{err: nil, tests: 0}, Err: nil, Key: boardYouTubeKey, Name: youtubeDisplay,
		Kind: accounts.KindYouTube, Host: youtubeHost, Status: StatusConnected, InSearch: true, PlaylistsOnly: true,
	})
	s.lineup.tallied(boardYouTubeKey, kindPlaylists, boardPlaylistCount)

	s.details.logins = map[string]youtube.Login{
		boardYouTubeKey: {Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true},
	}
	s.details.googles = map[string]bool{boardYouTubeKey: true}

	return s
}

// youtubeGoogleOffBoard returns the Sources view the kept Google sign-in board shows: the Sources
// board with a YouTube source after Plex that reads Brave's cookies and keeps a Google account's
// client and token with the account turned off, connected, with no playlists counted in this
// run, and Navidrome focused.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesState: the view.
func youtubeGoogleOffBoard(t *testing.T) *sourcesState {
	t.Helper()

	s := boardSources(t)
	s.lineup.add(Source{
		Browser: nil, Searcher: &testedServer{err: nil, tests: 0}, Err: nil, Key: boardYouTubeKey, Name: youtubeDisplay,
		Kind: accounts.KindYouTube, Host: youtubeHost, Status: StatusConnected, InSearch: true, PlaylistsOnly: true,
	})

	s.details.logins = map[string]youtube.Login{boardYouTubeKey: boardCookiesLogin()}
	s.details.googles = map[string]bool{boardYouTubeKey: true}

	return s
}

// TestYouTubeCards covers the cards of YouTube sources in each way of reaching the account: the
// host, the way as LoginOf reads it, a Google account turned off whose client and token the
// source keeps, the playlists once counted for a source with an account, and whether it is in
// search. The credentials show where the settings keep them whenever the source keeps a Google
// account, on or off, unless the store has lost them, and Sign in follows Test only while the
// Google account is on, beside browser cookies too. Edit and Remove end every card.
func TestYouTubeCards(t *testing.T) {
	t.Parallel()

	brave := &browsers.Cookies{Browser: "brave", Profile: ""}

	tests := []struct {
		login   youtube.Login
		err     error
		name    string
		backend string
		details string
		stored  string
		buttons []string
		known   bool
		kept    bool
	}{
		{
			name: "google", known: true, kept: true, login: youtube.Login{Channel: "nick", Google: true},
			details: "youtube.com · Google account · nick · 14 playlists · in search", stored: keyringCopy,
			buttons: []string{signin.TestCopy, signin.SignInCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "google without its credentials", known: true, kept: true, login: youtube.Login{Google: true},
			err:     fmt.Errorf("%w: %w", sources.ErrSignIn, secrets.ErrNotFound),
			details: "youtube.com · Google account · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{signin.TestCopy, signin.SignInCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "both", known: true, kept: true, login: youtube.Login{Cookies: brave, Channel: "nick", Google: true},
			details: "youtube.com · cookies from Brave · Google account · nick · 14 playlists · in search",
			stored:  keyringCopy, buttons: []string{signin.TestCopy, signin.SignInCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "google kept off with cookies", known: true, kept: true, login: youtube.Login{Cookies: brave},
			details: "youtube.com · cookies from Brave · Google account off · 14 playlists · in search",
			stored:  keyringCopy, buttons: []string{signin.TestCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "google kept off alone", known: true, kept: true, backend: fileBackend, login: youtube.Login{},
			details: "youtube.com · Google account off · in search", stored: encryptedFileCopy,
			buttons: []string{signin.TestCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "google forgotten with cookies", known: true, kept: false, login: youtube.Login{Cookies: brave},
			details: "youtube.com · cookies from Brave · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{signin.TestCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "cookies", known: true,
			login:   youtube.Login{Cookies: &browsers.Cookies{Browser: "chrome", Profile: "Profile 1"}, Google: false},
			details: "youtube.com · cookies from Chrome (Profile 1) · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{signin.TestCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "no account", known: true, login: youtube.Login{},
			details: "youtube.com · no account · in search", stored: noCredentialsCopy,
			buttons: []string{signin.TestCopy, editButtonCopy, dialog.RemoveCopy},
		},
		{
			name: "not read yet", known: false, details: "youtube.com · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{signin.TestCopy, editButtonCopy, dialog.RemoveCopy},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := testSources(t, []Source{{
				Key: boardYouTubeKey, Name: youtubeDisplay, Kind: accounts.KindYouTube, Err: tt.err,
				Status: StatusConnected, InSearch: true, PlaylistsOnly: true,
			}})
			s.lineup.tallied(boardYouTubeKey, kindPlaylists, boardPlaylistCount)
			s.details.backend = keyringBackend
			s.details.googles = map[string]bool{boardYouTubeKey: tt.kept}

			if tt.backend != "" {
				s.details.backend = tt.backend
			}

			if tt.known {
				s.details.logins = map[string]youtube.Login{boardYouTubeKey: tt.login}
			}

			card := s.cards()[0]
			assert.Equal(t, "YouTube", card.kind)
			assert.Equal(t, tt.details, card.details)
			assert.Equal(t, tt.stored, card.stored)
			assert.Equal(t, tt.buttons, card.buttons)
			src, ok := s.lineup.byKey(boardYouTubeKey)
			require.True(t, ok)
			assert.Equal(t, tt.login.Google, s.signsIn(&src), "enter signs in only while Google is on")
		})
	}
}

// TestYouTubeCardButtons covers the YouTube card of a Google account on the Sources view: each
// of its buttons is a zone of its own, a click on Test tests the source, a click on Sign in and
// enter ask to sign in to it, and t tests it.
func TestYouTubeCardButtons(t *testing.T) {
	t.Parallel()

	rig := newMouseRig(t, 120, 36)
	rig.m.lineup.add(Source{
		Browser: nil, Searcher: &testedServer{err: nil, tests: 0}, Err: nil, Key: boardYouTubeKey, Name: youtubeDisplay,
		Kind: accounts.KindYouTube, Host: youtubeHost, Status: StatusConnected, InSearch: true,
	})

	pressAndLoad(t, rig.m, tabPress(tabSources))

	sources := rig.m.view.sources
	sources.details.logins = map[string]youtube.Login{
		boardYouTubeKey: {Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true},
	}
	rig.m.keepZones()

	at := slices.IndexFunc(sources.lineup.list, func(src Source) bool { return src.Key == boardYouTubeKey })
	require.GreaterOrEqual(t, at, 0)

	_, top := rig.cellOf(t, "YouTube ─ YouTube", fullTop)

	signIn, row := rig.cellIn(t, " "+signin.SignInCopy+" ", top+cardCredentialsRow, 0)
	test, _ := rig.cellIn(t, " "+signin.TestCopy+" ", row, 0)
	assert.Equal(t, cardButtonZone{label: signin.SignInCopy, index: at}, rig.tagAt(signIn, row))
	assert.Equal(t, cardButtonZone{label: signin.TestCopy, index: at}, rig.tagAt(test, row))
	assert.Equal(t, signIn-dialog.ButtonGap-canvas.Width(" "+signin.TestCopy+" "), test, "the buttons are two cells apart")

	sources.cursor = 0

	clicked := cardButtonZone{label: signin.SignInCopy, index: at}.click(rig.m)
	require.NotNil(t, clicked)
	assert.Equal(t, signin.AgainMsg{Key: boardYouTubeKey}, clicked())
	assert.Equal(t, at, sources.cursor, "the click focuses the card")

	enter, handled := sources.key(keymap.Enter)
	require.True(t, handled)
	require.NotNil(t, enter)
	assert.Equal(t, signin.AgainMsg{Key: boardYouTubeKey}, enter(), "enter presses Sign in")

	for _, press := range []func() tea.Cmd{
		func() tea.Cmd { return cardButtonZone{label: signin.TestCopy, index: at}.click(rig.m) },
		func() tea.Cmd {
			cmd, _ := sources.key(testSourceKey)

			return cmd
		},
	} {
		cmd := press()
		require.NotNil(t, cmd)
		assert.IsType(t, sourceTestedMsg{}, cmd())
		delete(sources.testing, boardYouTubeKey)
	}
}

// TestYouTubeCardCountsListedPlaylists covers the YouTube card counting the playlists the
// Playlists view listed, as the sidebar does, since YouTube lists no albums to count.
func TestYouTubeCardCountsListedPlaylists(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModel(t, newFakePlaylists())
	pressAndLoad(t, m, tabPress(tabPlaylists))

	sources := m.view.sources
	sources.details.logins = map[string]youtube.Login{
		boardYouTubeKey: {Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true},
	}

	src, ok := m.lineup.byKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Contains(t, sources.youtubeCard(&src).details, "3 playlists")
}
