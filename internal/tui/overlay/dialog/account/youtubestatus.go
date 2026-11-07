// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Copy of the Add YouTube dialog, from its boards and in their voice.
const (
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
	// ytdlpCopy names yt-dlp before its version.
	ytdlpCopy = "yt-dlp "
	// brokenYtdlpCopy says yt-dlp is on the PATH but does not run.
	brokenYtdlpCopy = "yt-dlp does not run"
	// noRuntimeCopy says no JavaScript runtime yt-dlp supports is on the PATH.
	noRuntimeCopy = "no JS runtime"
	// tooNewCopy follows a runtime newer than yt-dlp supports.
	tooNewCopy = " too new"
)

// probeStatus returns the status line of what the check of yt-dlp found. It names yt-dlp's
// version and the JavaScript runtime it uses, as gofi doctor names it. That runtime is the first
// in its order with no error and not too old. The line warns when no runtime is found or the
// runtime is newer than yt-dlp supports. It reads as a failure when yt-dlp is missing or does not
// run.
//
// Parameters:
//   - tools: what was found.
//
// Returns:
//   - form.Status: the status line, such as "yt-dlp 2026.08.19 · deno 2.9.7".
func probeStatus(tools *youtubekind.Toolchain) form.Status {
	switch {
	case tools.Ytdlp.Path == "":
		kind := YouTube()

		return kind.Word(youtubekind.ErrNoYtdlp)
	case tools.Ytdlp.Err != nil:
		return form.Status{
			Text: brokenYtdlpCopy + style.Separator + signindialog.SeeDoctorCopy, Tone: form.ToneFailed,
		}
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
				Text: found + style.Separator + named + tooNewCopy + style.Separator + signindialog.SeeDoctorCopy,
				Tone: form.ToneWarn,
			}
		}

		return form.Status{Text: found + style.Separator + named, Tone: form.ToneDone}
	}

	return form.Status{
		Text: found + style.Separator + noRuntimeCopy + style.Separator + signindialog.SeeDoctorCopy,
		Tone: form.ToneWarn,
	}
}
