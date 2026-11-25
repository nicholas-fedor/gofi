// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// editBoard sets up the TUI state of the boards that edit sources and pick a browser:
//   - the help overlay over the Sources board.
//   - the Edit Navidrome dialog over the Sources board, with the focus on the name, for a source
//     that signs in with a password and for one that signs in with an API key.
//   - the Add YouTube dialog with the Browser cookies row checked and the browser menu open.
//   - the Edit YouTube dialog over the YouTube card board of a source that reads Brave's cookies
//     alone. It has the Google account row checked, a client typed in and the focus on its secret.
//   - the YouTube card of a source that reads Brave's cookies and keeps a Google account turned
//     off.
//
// The YouTube dialogs find Brave and Zen, as boardBrowsers lists them.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func editBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	switch board {
	case "help-overlay-120x36-sources":
		boardSources(t).show(vw)
		vw.help.Open = true
	case "flow-edit-navidrome-120x36":
		board := boardSources(t)
		board.show(vw)

		src, ok := board.set.ByKey(designtest.ServerKey)
		require.True(t, ok)

		showDialog(vw, accountdialog.NewEdit(accountdialog.Deps{Accounts: accounts.NewAccounts(t), Run: testRun(t)},
			kind.Subsonic(), &ask.Source{
				Key: src.Key, Name: src.Name, URL: vw.views.Sources.Server(designtest.ServerKey).URL,
				User: vw.views.Sources.Server(designtest.ServerKey).User, Method: vw.views.Sources.Server(designtest.ServerKey).Method,
			}))
	case "flow-edit-navidrome-120x36-api-key":
		boardSources(t).show(vw)

		showDialog(vw, accountdialog.NewEdit(accountdialog.Deps{Accounts: accounts.NewAccounts(t), Run: testRun(t)},
			kind.Subsonic(), &ask.Source{
				Key: designtest.ServerKey, Name: boardServerName, URL: "https://music.home.lan", User: "",
				Method: signin.MethodAPIKey,
			}))
	case "sources-120x36-youtube-google-off":
		youtubeGoogleOffBoard(t).show(vw)
	case "flow-add-youtube-120x36-browser-menu":
		boardSources(t).show(vw)
		showDialog(vw, browserMenuBoard(t))
	case "flow-edit-youtube-120x36":
		board := boardSources(t, youtubeBoardSource(accounts.YouTubeCookiesAccount()))
		board.set.Tallied(boardYouTubeKey, sourcelist.CountPlaylists, boardPlaylistCount)
		board.show(vw)
		showDialog(vw, editYouTubeBoard(t, board))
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
//   - *accountdialog.Dialog: the dialog.
func browserMenuBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	d := accountdialog.New(testYouTubeDeps(t, newFakeYouTube(t), library.BoardNow), kind.YouTube())
	landOpen(t, d)

	designtest.Keys(t, d, keymap.Space, keymap.NextFocus, keymap.Enter)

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
//   - *accountdialog.Dialog: the dialog.
func editYouTubeBoard(t *testing.T, board *sourcesBoard) *accountdialog.Dialog {
	t.Helper()

	src, ok := board.set.ByKey(boardYouTubeKey)
	require.True(t, ok)

	deps := testYouTubeDeps(t, newFakeYouTube(t), library.BoardNow)
	deps.Logins = board.view.YouTubeLogin

	d := accountdialog.NewEdit(deps, kind.YouTube(), &ask.Source{Key: src.Key, Name: src.Name, URL: "", User: "", Method: ""})
	landOpen(t, d)

	// From the Name field, past the Browser cookies row and its pickers, to the Google account
	// row, which space checks, and its Client ID field.
	designtest.Keys(t, d, keymap.NextFocus, keymap.NextFocus, keymap.NextFocus, keymap.NextFocus, keymap.Space,
		keymap.NextFocus)
	d.Paste(accounts.BoardClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(accounts.BoardClientSecret)

	t.Cleanup(d.Release)

	return d
}
