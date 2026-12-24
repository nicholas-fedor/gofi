// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// serviceBoards returns how the rig builds the flow boards of the services that sign in through a
// fake on the network, which are YouTube and SoundCloud:
//   - the Add YouTube dialog with a Google account's client typed in, with its browser menu open,
//     or showing the Google code that expires in 29:41.
//   - the Add YouTube dialog without yt-dlp, with the browser cookies off or on.
//   - the Edit YouTube dialog of a source that reads Brave's cookies, adding a Google account.
//   - the Add SoundCloud dialog with an app's client typed in, or waiting for the user to allow
//     gofi.
//
// It is called outside the synctest bubble the build runs in, since the fakes on the network are
// started here and a bubble cannot wait on them.
//
// Parameters:
//   - t: the test, whose end stops the fakes.
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func serviceBoards(t *testing.T, board string) (boardBuild, bool) {
	t.Helper()

	switch board {
	case "flow-add-youtube-120x36":
		return serviceFlowBoard(newServiceAccounts(t), menuYouTube, typeGoogleClient), true
	case "flow-add-youtube-120x36-browser-menu":
		return serviceFlowBoard(newServiceAccounts(t), menuYouTube, func(r *rig.Rig) {
			r.Press(keymap.Space, keymap.NextFocus, keymap.Enter)
		}), true
	case "flow-add-youtube-120x36-no-ytdlp":
		return serviceFlowBoard(withoutYtdlp(t), menuYouTube, typeGoogleClient), true
	case "flow-add-youtube-120x36-no-ytdlp-cookies":
		return serviceFlowBoard(withoutYtdlp(t), menuYouTube, func(r *rig.Rig) {
			// The browser and its profile follow the cookies' row once it is on.
			r.Press(keymap.Space, keymap.NextFocus, keymap.NextFocus)
			typeGoogleClient(r)
		}), true
	case "flow-add-youtube-120x36-google-code":
		accts := newServiceAccounts(t)
		accts.YouTube.Hold = true

		return serviceFlowBoard(accts, menuYouTube, func(r *rig.Rig) {
			typeGoogleClient(r)
			r.Press(keymap.Enter)
			// The code came at once, and the wait for its approval goes on.
			time.Sleep(accountstest.GoogleCodeLife - accountstest.BoardGoogleLeft - time.Second/2)
		}), true
	case "flow-edit-youtube-120x36":
		return editYouTubeBoard(newServiceAccounts(t)), true
	case "flow-add-soundcloud-120x36":
		return serviceFlowBoard(newServiceAccounts(t), menuSoundCloud, func(r *rig.Rig) {
			paste(r, "a3Fq9ZkR2mXw7LpT0vBn4CyH6sJd8EuQ")
			r.Press(keymap.NextFocus)
			paste(r, "Rk2xV9mPq4LtW7nB0cZs3HyD8fJu6EaG")
		}), true
	case "flow-add-soundcloud-120x36-authorize":
		return serviceFlowBoard(newServiceAccounts(t), menuSoundCloud, func(r *rig.Rig) {
			paste(r, soundcloudtest.ClientID)
			r.Press(keymap.NextFocus)
			paste(r, soundcloudtest.ClientSecret)
			// The sign-in starts, and the command that waits for the user to allow gofi is not run.
			// The sign-in listens for the browser's redirect, which a synctest bubble cannot hold.
			r.Update(r.Pressed(keymap.Enter))
		}), true
	default:
		return nil, false
	}
}

// serviceFlowBoard returns the build of a board whose add dialog opens from the add menu's row over
// the Sources board. The dialog signs in through the fakes passed in, and a function fills it in.
//
// For YouTube, the commands that wait on a timer or on a call its fake makes wait are left waiting
// once the Sources board shows.
//
// Parameters:
//   - accts: the sign-in.
//   - row: the add menu's row.
//   - fill: fills in the dialog.
//
// Returns:
//   - boardBuild: the build.
func serviceFlowBoard(accts *accountstest.Accounts, row int, fill func(r *rig.Rig)) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := designConfig(t, sourcesLineup())
		cfg.SignIn = accts

		r := showSources(t, board, width, height, cfg)
		if row == menuYouTube {
			r.HoldTimers()
		}

		r.Press(keymap.New)
		r.Press(repeat(keymap.Down, row)...)
		r.Press(keymap.Enter)
		fill(r)

		return r
	}
}

// editYouTubeBoard returns the build of the Edit YouTube board, over the Sources board with a
// YouTube source after Plex that reads Brave's cookies alone.
//
// Its Edit dialog adds a Google account and types its client ID and secret.
//
// Parameters:
//   - accts: the sign-in.
//
// Returns:
//   - boardBuild: the build.
func editYouTubeBoard(accts *accountstest.Accounts) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		youtube := youtubeBoardSource(accountstest.YouTubeCookiesAccount())
		cfg := designConfig(t, append(sourcesLineup(), youtube.src))
		cfg.SignIn = accts
		cfg.Accounts.Listed = append(cfg.Accounts.Listed, youtube.acct)

		r := showSources(t, board, width, height, cfg)
		r.HoldTimers()
		r.Press(keymap.Down, keymap.Down, keymap.Edit)
		r.Press(keymap.NextFocus, keymap.NextFocus, keymap.NextFocus, keymap.NextFocus, keymap.Space, keymap.NextFocus)
		paste(r, accountstest.BoardClientID)
		r.Press(keymap.NextFocus)
		paste(r, accountstest.BoardClientSecret)

		return r
	}
}

// newServiceAccounts returns the sign-in of the service boards.
//
// It holds the design boards' fakes, with a YouTube fake that adds the YouTube source the boards
// list and a SoundCloud fake that adds the SoundCloud one.
//
// Parameters:
//   - t: the test, whose end stops the fakes on the network.
//
// Returns:
//   - *accountstest.Accounts: the sign-in.
func newServiceAccounts(t *testing.T) *accountstest.Accounts {
	t.Helper()

	accts := designSignIn(t)
	accts.YouTube = accountstest.NewYouTube(t, &source.Connection{
		Key: boardYouTubeKey, Name: "YouTube", Kind: "youtube", Label: "YouTube", Host: youtubeHost, InSearch: true,
		Status: source.StatusUnchecked,
	})
	accts.SoundCloud = accountstest.NewSoundCloud(t, new(boardSoundCloudSource()))

	return accts
}

// withoutYtdlp returns the sign-in of the service boards on a computer without yt-dlp.
//
// Parameters:
//   - t: the test, whose end stops the fakes on the network.
//
// Returns:
//   - *accountstest.Accounts: the sign-in.
func withoutYtdlp(t *testing.T) *accountstest.Accounts {
	t.Helper()

	accts := newServiceAccounts(t)
	accts.YouTube.Tools = toolchain.Toolchain{}

	return accts
}

// typeGoogleClient adds a Google account to the YouTube dialog and types its client ID and secret.
//
// Parameters:
//   - r: the TUI, with the dialog open on its first control.
func typeGoogleClient(r *rig.Rig) {
	r.Press(keymap.NextFocus, keymap.Space, keymap.NextFocus)
	paste(r, accountstest.BoardClientID)
	r.Press(keymap.NextFocus)
	paste(r, accountstest.BoardClientSecret)
}
