// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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

		vw.dialog = newSubsonicEdit(nil, testRun(t), &src, vw.sources.details.servers[designtest.ServerKey])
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

// browserMenuBoard returns the Add YouTube dialog its browser menu board shows: yt-dlp checked,
// Brave and Zen found, the Browser cookies row checked, and the browser menu open on Brave.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *youtubeDialog: the dialog.
func browserMenuBoard(t *testing.T) *youtubeDialog {
	t.Helper()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeCookies)
	landOpen(t, d)

	d.focus = youtubeBrowserControl
	youtubeKeys(t, d, keymap.Enter)
	require.True(t, d.menu.open)

	t.Cleanup(d.Release)

	return d
}

// editYouTubeBoard returns the Edit YouTube dialog its board shows: the YouTube source of the
// sources s lists, yt-dlp checked, Brave and Zen found, the source's Browser cookies row checked,
// and the Google account row checked with the client ID and secret typed in and the focus on the
// secret.
//
// Parameters:
//   - t: the test.
//   - s: the Sources view.
//
// Returns:
//   - *youtubeDialog: the dialog.
func editYouTubeBoard(t *testing.T, s *sourcesState) *youtubeDialog {
	t.Helper()

	src, ok := s.lineup.byKey(boardYouTubeKey)
	require.True(t, ok)

	d := newYouTubeEdit(t.Context(), newFakeYouTube(t), testRun(t), designNow, &src, s.details.logins[src.Key],
		s.details.googles[src.Key])
	landOpen(t, d)

	d.check(youtubeGoogleControl)

	d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewMaskedInput()
	d.clientSecret.Insert(boardClientSecret)
	d.focus = youtubeSecretControl

	t.Cleanup(d.Release)

	return d
}
