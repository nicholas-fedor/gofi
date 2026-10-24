// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"

	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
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
		boardSources(t).show(vw)
		vw.help.Open = true
	case "flow-edit-navidrome-120x36":
		board := boardSources(t)
		board.show(vw)

		src, ok := board.set.byKey(designtest.ServerKey)
		require.True(t, ok)

		vw.dialog = subsonicdialog.NewEdit(subsonicdialog.Deps{Adder: nil, Editor: nil, Run: testRun(t)},
			signinSource(&src, vw.sources.Server(designtest.ServerKey)))
	case "sources-120x36-youtube-google-off":
		youtubeGoogleOffBoard(t).show(vw)
	case "flow-add-youtube-120x36-browser-menu":
		boardSources(t).show(vw)
		vw.dialog = browserMenuBoard(t)
	case "flow-edit-youtube-120x36":
		board := boardSources(t, youtubeBoardSource(designtest.YouTubeCookiesAccount()))
		board.set.tallied(boardYouTubeKey, kindPlaylists, boardPlaylistCount)
		board.show(vw)
		vw.dialog = editYouTubeBoard(t, board)
	default:
		return false
	}

	return true
}

// browserMenuBoard returns the Add YouTube dialog of the browser menu board, through the keys a
// user would give it: the Browser cookies row checked with the browsers found, and the browser
// picker's menu open.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *youtubedialog.Dialog[roster.Source]: the dialog.
func browserMenuBoard(t *testing.T) *youtubedialog.Dialog[roster.Source] {
	t.Helper()

	d := youtubedialog.New(testYouTubeDeps(t, newFakeYouTube(t), designtest.BoardNow), youtube.ModeCookies)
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
//   - board: the Sources view, whose cards say how the source reaches the account.
//
// Returns:
//   - *youtubedialog.Dialog[roster.Source]: the dialog.
func editYouTubeBoard(t *testing.T, board *sourcesBoard) *youtubedialog.Dialog[roster.Source] {
	t.Helper()

	src, ok := board.set.byKey(boardYouTubeKey)
	require.True(t, ok)

	login, kept := board.view.YouTubeLogin(src.Key)
	d := youtubedialog.NewEdit(testYouTubeDeps(t, newFakeYouTube(t), designtest.BoardNow),
		&signin.Source{Key: src.Key, Name: src.Name, URL: "", User: ""}, login, kept)
	landOpen(t, d)

	d.UseGoogle()
	d.Paste(designtest.BoardClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(designtest.BoardClientSecret)

	t.Cleanup(d.Release)

	return d
}
