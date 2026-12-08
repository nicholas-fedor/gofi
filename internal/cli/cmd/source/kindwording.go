// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// addRefused names the manager's refusal of an add before anything is asked. A name no source may
// take, or one another source has, fails as it is. A kind that is not ready fails as its sign-in's
// failures do, as when a missing yt-dlp says to install it.
//
// Parameters:
//   - add: the kind's addition, whose failure starts the refusal's text.
//   - name: the source's name.
//   - err: the refusal.
//
// Returns:
//   - error: the refusal, wrapped as it reads.
func addRefused(add *addition, name string, err error) error {
	switch {
	case errors.Is(err, accounts.ErrBadName), errors.Is(err, accounts.ErrReservedName),
		errors.Is(err, accounts.ErrExists), errors.Is(err, manager.ErrUnknownKind):
		return err
	default:
		return signInFailed(add, name, "", err)
	}
}

// signInFailed names the failure of a new source's sign-in, starting as the kind's addition words
// it, such as add and the source's name.
//
// A missing yt-dlp says to install it. An account of several choices, such as a Plex account
// with several servers, says to name one with --server. A Google sign-in's failure reads as a
// sign-in to Google, apart from a sign-in the user did not approve in time, or one the terminal
// cannot take, which fails as it is.
//
// Parameters:
//   - add: the kind's addition.
//   - name: the source's name.
//   - method: the sign-in method, or "" for a refusal before the sign-in.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped.
func signInFailed(add *addition, name, method string, err error) error {
	failure := fmt.Sprintf(add.failure, name)

	switch {
	case errors.Is(err, toolchain.ErrNoYtdlp):
		return fmt.Errorf("%s: %w (%s)", failure, err, installYtdlp)
	case errors.Is(err, signin.ErrSeveralChoices):
		return fmt.Errorf("%s: %w (name one with --server)", failure, err)
	case method != signin.MethodGoogle:
		return fmt.Errorf("%s: %w", failure, err)
	case errors.Is(err, steps.ErrNotApproved), errors.Is(err, signin.ErrNeedsUser):
		return err
	default:
		return fmt.Errorf("%s: %w", googleFailure, err)
	}
}

// againFailed names the failure of a sign-in again, which source edit makes, as the kind's
// addition words it.
//
// Parameters:
//   - add: the kind's addition.
//   - err: the failure.
//
// Returns:
//   - error: err, wrapped with the addition's again when it words one.
func againFailed(add *addition, err error) error {
	if add.again == "" {
		return err
	}

	return fmt.Errorf("%s: %w", add.again, err)
}

// addedSummary reports a server added, with what the sign-in found, such as its software.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added.
//
// Returns:
//   - error: the write failure.
func addedSummary(out io.Writer, added *addedSource) error {
	return output.Line(out, "Added %s (%s).\n", added.name, added.found.Summary)
}

// addedPlex reports a Plex server added, with the address gofi connects to it at.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added.
//
// Returns:
//   - error: the write failure.
func addedPlex(out io.Writer, added *addedSource) error {
	return output.Line(out, "Added %s (%s at %s).\n", added.name, added.found.Summary, added.account.URL)
}

// addedSoundCloud reports a SoundCloud account added, with its user. The account shows in gofi
// from its next start.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added.
//
// Returns:
//   - error: the write failure.
func addedSoundCloud(out io.Writer, added *addedSource) error {
	return output.Line(out, "Added %s (SoundCloud · %s). It shows in gofi from its next start.\n", added.name,
		added.account.User)
}

// addedYouTube reports a YouTube source added, with how it reaches the account. The source plays
// through yt-dlp and shows in gofi from its next start.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added, whose note is yt-dlp's version.
//
// Returns:
//   - error: the source's sign-in gofi cannot read, or the write failure.
func addedYouTube(out io.Writer, added *addedSource) error {
	login, err := youtubelogin.Of(added.account)
	if err != nil {
		return fmt.Errorf("add %s: %w", added.name, err)
	}

	switch {
	case login.Google:
		return output.Line(out, "Added %s (%s), which plays YouTube through yt-dlp %s. It shows in gofi from its "+
			"next start.\n", added.name, login.Summary(), added.note)
	case login.Cookies != nil:
		return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s with cookies from %s. It shows "+
			"in gofi from its next start.\n", added.name, added.note, browsers.Title(login.Cookies.Browser))
	default:
		return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s. It shows in gofi from its next "+
			"start.\n", added.name, added.note)
	}
}

// youTubeHelp returns the full help of "source add youtube".
//
// Parameters:
//   - decl: YouTube's declaration, whose name a source gets unless the user names it.
//
// Returns:
//   - string: the help.
func youTubeHelp(decl *accounts.Declaration) string {
	return "Turn on YouTube and YouTube Music, played through the yt-dlp you install, which needs a " +
		"JavaScript runtime such as Deno. gofi doctor checks both. The source is called " + decl.DefaultName +
		" unless you name it, and shows in gofi from its next start. gofi source remove " + decl.DefaultName +
		" turns it off.\n\n" +
		"With no flag, gofi reads YouTube as an anonymous viewer and keeps no credentials. " +
		"--cookies-from-browser has yt-dlp read your YouTube session from a browser for your playlists, " +
		"searches and playback, and gofi keeps only the browser and profile names. --google lists your " +
		"playlists through the YouTube Data API with your own Google Cloud OAuth client of the TVs and " +
		"Limited Input devices type. gofi asks for its client ID and secret on the terminal and shows a code " +
		"to enter at google.com/device. It keeps the client and the refresh token in the secrets store. " +
		"Search and playback stay anonymous with a Google account alone. With both, your playlists list " +
		"through the API. Watch later, History, search and playback then read the browser's session."
}

// soundCloudHelp returns the full help of "source add soundcloud".
//
// Parameters:
//   - decl: SoundCloud's declaration, whose app method names the redirect address to register and
//     whose name a source gets unless the user names it.
//
// Returns:
//   - string: the help.
func soundCloudHelp(decl *accounts.Declaration) string {
	redirect := ""

	app, err := signin.MethodNamed(decl.Methods, signin.MethodApp)
	if err == nil {
		redirect = app.Redirect
	}

	return "Add your SoundCloud account through SoundCloud's API with your own app. You register the app at " +
		"soundcloud.com/you/apps, and SoundCloud reviews it. Register " + redirect + " as its " +
		"redirect URI. gofi asks for the app's client ID and secret on the terminal, never as flags. It " +
		"prints a link to sign in, then keeps the client and the account's refresh token in the secrets " +
		"store. When the " +
		"browser runs on this machine, gofi finishes the sign-in once it reaches " + redirect +
		". When it runs on another machine, such as over SSH, paste the address it ended on. The source is " +
		"called " + decl.DefaultName + " unless you name it, and shows in gofi from its next start."
}
