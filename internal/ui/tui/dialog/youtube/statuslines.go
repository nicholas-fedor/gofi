// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Copy of the Add YouTube dialog, from its boards and in their voice.
const (
	// title is the dialog's title.
	title = "Add YouTube"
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

// failure returns the status line of a failed add or sign-in: the failures of yt-dlp,
// the browser profile and Google's sign-in in the dialog's own words, and any other as the flows
// name it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func failure(err error) form.Status {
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
		text = status.CodeExpiredCopy
	case errors.Is(err, google.ErrAPIDisabled):
		text = apiDisabledCopy
	case errors.Is(err, google.ErrQuota):
		text = quotaCopy
	default:
		return status.Failed(err)
	}

	return form.Status{Text: text, Tone: form.ToneFailed}
}
