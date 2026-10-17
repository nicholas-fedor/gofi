// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"

	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// editBoard sets up the TUI state of the boards that edit sources and pick a browser: the help
// overlay over the Sources board, the Edit Navidrome dialog over it with the focus on the name,
// the Add YouTube dialog with the Browser cookies row checked and the browser menu open, and the
// Edit YouTube dialog over the YouTube card board of a source that reads Brave's cookies alone,
// with the Google account row checked, a client typed in and the focus on its secret, and the
// YouTube card of a source that reads Brave's cookies and keeps a Google account turned off. The
// YouTube dialogs find Brave and Zen, as boardBrowsers lists them.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func editBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "help-overlay-120x36-sources":
		vw.tab = tabSources
		vw.sources = boardSources(t)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)
		vw.help.Open = true
	case "flow-edit-navidrome-120x36":
		vw.tab = tabSources
		vw.sources = boardSources(t)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)

		src, ok := vw.sources.lineup.byKey(designtest.ServerKey)
		require.True(t, ok)

		vw.dialog = subsonicdialog.NewEdit(subsonicdialog.Deps{Adder: nil, Editor: nil, Run: testRun(t)},
			signinSource(&src, vw.sources.details.servers[designtest.ServerKey]))
	case "sources-120x36-youtube-google-off":
		vw.tab = tabSources
		vw.sources = youtubeGoogleOffBoard(t)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)
	case "flow-add-youtube-120x36-browser-menu":
		vw.tab = tabSources
		vw.sources = boardSources(t)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)
		vw.dialog = browserMenuBoard(t)
	case "flow-edit-youtube-120x36":
		vw.tab = tabSources
		vw.sources = youtubeSourcesBoard(t)
		vw.sources.details.logins[boardYouTubeKey] = boardCookiesLogin()
		delete(vw.sources.details.googles, boardYouTubeKey)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)
		vw.dialog = editYouTubeBoard(t, vw.sources)
	default:
		return false
	}

	return true
}

// boardCookiesLogin returns how the YouTube source of the Edit YouTube board reaches the account:
// Brave's cookies, from the profile it used last.
//
// Returns:
//   - youtube.Login: the sign-in.
func boardCookiesLogin() youtube.Login {
	return youtube.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false}
}

// browserMenuBoard returns the Add YouTube dialog of the browser menu board, through the keys a
// user would give it: the Browser cookies row checked with the browsers found, and the browser
// picker's menu open.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *youtubedialog.Dialog[Source]: the dialog.
func browserMenuBoard(t *testing.T) *youtubedialog.Dialog[Source] {
	t.Helper()

	d := youtubedialog.New(testYouTubeDeps(t, newFakeYouTube(t), designNow), youtube.ModeCookies)
	landOpen(t, d)

	designtest.Keys(t, d, keymap.NextFocus, keymap.Enter)

	t.Cleanup(d.Release)

	return d
}

// editYouTubeBoard returns the Edit dialog of the Edit YouTube board's source: Brave's cookies
// checked, the Google account row checked with the client ID and secret typed in, and the focus
// on the secret.
//
// Parameters:
//   - t: the test.
//   - s: the Sources view, whose cards say how the source reaches the account.
//
// Returns:
//   - *youtubedialog.Dialog[Source]: the dialog.
func editYouTubeBoard(t *testing.T, s *sourcesState) *youtubedialog.Dialog[Source] {
	t.Helper()

	src, ok := s.lineup.byKey(boardYouTubeKey)
	require.True(t, ok)

	d := youtubedialog.NewEdit(testYouTubeDeps(t, newFakeYouTube(t), designNow),
		&signin.Source{Key: src.Key, Name: src.Name, URL: "", User: ""}, s.details.logins[src.Key],
		s.details.googles[src.Key])
	landOpen(t, d)

	d.UseGoogle()
	d.Paste(designtest.BoardClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(designtest.BoardClientSecret)

	t.Cleanup(d.Release)

	return d
}
