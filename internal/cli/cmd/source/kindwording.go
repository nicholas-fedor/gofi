// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// signInFailed names the failure of a new source's sign-in, starting as the kind's addition words
// it, such as add and the source's name.
//
// A missing yt-dlp says to install it. An account of several choices, such as a Plex account with
// several servers, says to name one with --server. A Google sign-in's failure reads as a sign-in to
// Google. A sign-in the user did not approve in time and one the terminal cannot take fail as they
// are.
//
// Parameters:
//   - add: the kind's addition.
//   - name: the source's name.
//   - method: the sign-in method.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped.
func signInFailed(add *addition, name, method string, err error) error {
	failure := fmt.Sprintf(add.failure, name)

	switch {
	case errors.Is(err, signin.ErrSeveralChoices):
		return fmt.Errorf("%s: %w (name one with --server)", failure, err)
	case errors.Is(err, toolchain.ErrNoYtdlp), method != signin.MethodGoogle:
		return fmt.Errorf("%s: %w", failure, hintYtdlp(err))
	case errors.Is(err, steps.ErrNotApproved), errors.Is(err, signin.ErrNeedsUser):
		return err
	default:
		return fmt.Errorf("%s: %w", googleFailure, err)
	}
}

// againFailed names the failure of a sign-in again, which source edit makes.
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

// addedSoundCloud reports a SoundCloud account added, with its user. The account shows in gofi from
// its next start.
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

// addedYouTube reports a YouTube source added, with how it reaches the account and the yt-dlp found.
// The source shows in gofi from its next start.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added.
//
// Returns:
//   - error: the write failure.
func addedYouTube(out io.Writer, added *addedSource) error {
	return output.Line(out, "Added %s (%s). It shows in gofi from its next start.\n", added.name, added.found.Summary)
}

// hintYtdlp says to install yt-dlp in a failure for the lack of it.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: err with the hint, or err as it is for another failure.
func hintYtdlp(err error) error {
	if errors.Is(err, toolchain.ErrNoYtdlp) {
		return fmt.Errorf("%w (%s)", err, installYtdlp)
	}

	return err
}

// youTubeHelp returns the full help of "source add youtube".
//
// Parameters:
//   - decl: YouTube's declaration. A source gets its name unless the user names it.
//
// Returns:
//   - string: the help.
func youTubeHelp(decl *accounts.Declaration) string {
	return "Add YouTube and YouTube Music. The source is called " + decl.DefaultName + " unless you name it.\n\n" +
		"Browser cookies and live streams need yt-dlp and a JavaScript runtime like Deno. gofi doctor checks " +
		"both.\n\n" +
		"Without a flag, gofi searches and plays without an account. Use one flag or both to list your " +
		"playlists. Quit gofi first."
}

// soundCloudHelp returns the full help of "source add soundcloud".
//
// Parameters:
//   - decl: SoundCloud's declaration, whose app method gives the redirect address to register. A
//     source gets its name unless the user names it.
//
// Returns:
//   - string: the help.
func soundCloudHelp(decl *accounts.Declaration) string {
	redirect := ""

	app, err := signin.MethodNamed(decl.Methods, signin.MethodApp)
	if err == nil {
		redirect = app.Redirect
	}

	return "Add your SoundCloud account through an app you register at soundcloud.com/you/apps. Set the app's " +
		"redirect URI to " + redirect + ". The source is called " + decl.DefaultName +
		" unless you name it.\n\n" +
		"gofi asks for the app's client ID and secret. It then prints a link to sign in. When your browser " +
		"runs on another machine, paste the address it ends on. Quit gofi first."
}
