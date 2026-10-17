// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Copy of the Add YouTube dialog, from its boards and in their voice.
const (
	// youtubeTitle is the dialog's title.
	youtubeTitle = "Add YouTube"
	// checkingYtdlpCopy is the status line while the check of yt-dlp runs.
	checkingYtdlpCopy = "Checking yt-dlp…"
	// cookiesCopy names the row of a browser's cookies.
	cookiesCopy = "Browser cookies"
	// cookiesNote says what the browser cookies reach.
	cookiesNote = "Plays and lists Watch later and History."
	// browserCopy labels the browser picker.
	browserCopy = "Browser"
	// profileCopy labels the browser profile.
	profileCopy = "Profile"
	// googleCopy names the row of a Google account.
	googleCopy = "Google account"
	// googleNote says what the Google account reaches.
	googleNote = "Lists your playlists through the API."
	// clientIDCopy labels the OAuth client ID.
	clientIDCopy = "Client ID"
	// clientSecretCopy labels the OAuth client secret.
	clientSecretCopy = "Client secret"
	// clientIDWhat names the client ID in the status line of a field left empty.
	clientIDWhat = "client ID"
	// clientSecretWhat names the client secret in the status line of a field left empty.
	clientSecretWhat = "client secret"
	// goToCopy starts the line above the code, before Google's device page.
	goToCopy = "Go to "
	// ytdlpCopy names yt-dlp before its version.
	ytdlpCopy = "yt-dlp "
	// seeDoctorCopy ends a status line of yt-dlp that gofi doctor says more about.
	seeDoctorCopy = "see gofi doctor"
	// noYtdlpCopy says yt-dlp is not on the PATH.
	noYtdlpCopy = "yt-dlp not found"
	// brokenYtdlpCopy says yt-dlp is on the PATH but does not run.
	brokenYtdlpCopy = "yt-dlp does not run"
	// noRuntimeCopy says no JavaScript runtime yt-dlp supports is on the PATH.
	noRuntimeCopy = "no JS runtime"
	// tooNewCopy follows a runtime newer than yt-dlp supports.
	tooNewCopy = " too new"
	// badProfileCopy is the status line of a profile yt-dlp cannot read.
	badProfileCopy = "The profile cannot start with - or hold ::"
	// badClientCopy is the status line of an OAuth client Google refuses.
	badClientCopy = "Wrong client, or not the TVs and Limited Input type"
	// deniedCopy is the status line of a sign-in the user refused in the Google account.
	deniedCopy = "The Google account denied access"
	// apiDisabledCopy is the status line of a project without the YouTube Data API.
	apiDisabledCopy = "Enable the YouTube Data API v3 in the Cloud project"
	// quotaCopy is the status line of a project over its YouTube Data API quota.
	quotaCopy = "The Cloud project used up its YouTube quota for today"
)

// openYouTube opens the Add YouTube dialog with the rows mode names checked, which checks yt-dlp as it opens,
// unless the model has nothing to add YouTube sources with.
//
// Parameters:
//   - mode: the ways checked as the dialog opens, [youtube.ModeNone] for neither.
//
// Returns:
//   - tea.Cmd: the check of yt-dlp, or nil.
func (m *Model) openYouTube(mode youtube.Mode) tea.Cmd {
	if m.opts.YouTube == nil {
		return nil
	}

	dialog := newYouTubeDialog(m.ctx, m.opts.YouTube, m.run, m.view.now, mode)
	if !m.openDialog(dialog) {
		return nil
	}

	return dialog.open()
}

// openYouTubeSignIn opens the dialog that signs in to a YouTube source's Google account again,
// which asks Google for a code as it opens, unless the model has nothing to sign in with.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the call for the code, or nil.
func (m *Model) openYouTubeSignIn(src *Source) tea.Cmd {
	if m.opts.YouTube == nil {
		return nil
	}

	dialog := newYouTubeSignIn(m.ctx, m.opts.YouTube, m.run, m.view.now, src)
	if !m.openDialog(dialog) {
		return nil
	}

	return dialog.open()
}

// landYouTube takes in the outcome of adding a YouTube source, or of signing in to its Google
// account again, as the servers' outcomes are taken in: an added source joins the sources and a
// source signed in to takes the old one's place, and either is tested at once. A failed add is
// add or edit is logged, unless its dialog stopped it, and the dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources, or nil when the add
//     failed.
func (m *Model) landYouTube(msg *youtubeAddedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.err, context.Canceled):
		return nil
	case msg.err != nil:
		m.log.Warn().Err(msg.err).Msg("could not save the YouTube source")

		return nil
	case msg.relinked:
		return m.replaceSource(msg.src)
	default:
		return m.joinSource(msg.src)
	}
}

// probeStatus returns the status line of what the check of yt-dlp found: yt-dlp's version and
// the JavaScript runtime it uses, the first in its order with no error and not too old, as gofi
// doctor names it, with a warning when none is found or it is newer than yt-dlp supports, and a
// failure when yt-dlp is missing or does not run.
//
// Parameters:
//   - tools: what was found.
//
// Returns:
//   - form.Status: the status line, such as "yt-dlp 2026.08.19 · deno 2.9.7".
func probeStatus(tools *ytdlp.Toolchain) form.Status {
	switch {
	case tools.Ytdlp.Path == "":
		return form.Status{Text: noYtdlpCopy + style.Separator + seeDoctorCopy, Tone: form.ToneFailed}
	case tools.Ytdlp.Err != nil:
		return form.Status{Text: brokenYtdlpCopy + style.Separator + seeDoctorCopy, Tone: form.ToneFailed}
	default:
	}

	found := ytdlpCopy + tools.Ytdlp.Version

	for i := range tools.Runtimes {
		rt := &tools.Runtimes[i]
		if rt.Err != nil || rt.TooOld() {
			continue
		}

		named := rt.Name
		if rt.Version != "" {
			named += " " + rt.Version
		}

		if rt.TooNew() {
			return form.Status{
				Text: found + style.Separator + named + tooNewCopy + style.Separator + seeDoctorCopy,
				Tone: form.ToneWarn,
			}
		}

		return form.Status{Text: found + style.Separator + named, Tone: form.ToneDone}
	}

	return form.Status{
		Text: found + style.Separator + noRuntimeCopy + style.Separator + seeDoctorCopy, Tone: form.ToneWarn,
	}
}

// youtubeFailedStatus returns the status line of a failed add or sign-in: the failures of yt-dlp,
// the browser profile and Google's sign-in in the dialog's own words, and any other as the flows
// name it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func youtubeFailedStatus(err error) form.Status {
	var text string

	switch {
	case errors.Is(err, ytdlp.ErrNoYtdlp):
		text = noYtdlpCopy + style.Separator + seeDoctorCopy
	case errors.Is(err, browsers.ErrBadProfile):
		text = badProfileCopy
	case errors.Is(err, google.ErrInvalidClient):
		text = badClientCopy
	case errors.Is(err, google.ErrDenied):
		text = deniedCopy
	case errors.Is(err, google.ErrCodeExpired):
		text = codeExpiredCopy
	case errors.Is(err, google.ErrAPIDisabled):
		text = apiDisabledCopy
	case errors.Is(err, google.ErrQuota):
		text = quotaCopy
	default:
		return failedStatus(err)
	}

	return form.Status{Text: text, Tone: form.ToneFailed}
}
