// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// Copy of the Add YouTube dialog, from its boards and in their voice.
const (
	// checkingYtdlpCopy is the status line while the check of yt-dlp runs.
	checkingYtdlpCopy = "Checking yt-dlp…"
	// cookiesCopy names the row of a browser's cookies.
	cookiesCopy = "Browser cookies"
	// cookiesNote says what the source does with the browser cookies.
	cookiesNote = "Plays and lists Watch later and History."
	// browserCopy labels the browser picker.
	browserCopy = "Browser"
	// profileCopy labels the browser profile.
	profileCopy = "Profile"
	// googleCopy names the row of a Google account.
	googleCopy = "Google account"
	// googleNote says what the source does with the Google account.
	googleNote = "Lists your playlists through the API."
	// ytdlpCopy names yt-dlp before its version.
	ytdlpCopy = caption.YtdlpLabel + " "
	// needYtdlpCopy ends the line of a yt-dlp that is not found, with what goes without it.
	needYtdlpCopy = "live streams and cookies need it"
	// seeDoctorCopy ends a line that gofi doctor says more about.
	seeDoctorCopy = "see gofi doctor"
)

// ytdlpStatus returns the status line of what the check of yt-dlp found.
//
// It names yt-dlp's version and the JavaScript runtime it uses, or what is wrong with yt-dlp in the words
// of the source's card. A missing yt-dlp is a warning while the Browser cookies row is checked, and else
// a note.
//
// Returns:
//   - form.Status: the status line, such as "yt-dlp 2026.08.19 · deno 2.9.7".
func (f *Form) ytdlpStatus() form.Status {
	if f.tools == nil {
		return form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}
	}

	trouble := caption.YtdlpTrouble(f.tools)
	// The version of a yt-dlp that does not run is not known.
	advice := ytdlpCopy + format.Join(f.tools.Ytdlp.Version, trouble, seeDoctorCopy)

	switch f.tools.Health() {
	case toolchain.Found, toolchain.Proved:
		found := format.Join(f.tools.Ytdlp.Version, f.tools.Runtime().String())

		return form.Status{Text: ytdlpCopy + found, Tone: form.ToneDone}
	case toolchain.Missing:
		if f.cookies {
			return form.Status{Text: f.word(toolchain.ErrNoYtdlp).Text, Tone: form.ToneWarn}
		}

		return form.Status{Text: ytdlpCopy + format.Join(trouble, needYtdlpCopy), Tone: form.ToneNote}
	case toolchain.Failed:
		return form.Status{Text: advice, Tone: form.ToneFailed}
	default:
		return form.Status{Text: advice, Tone: form.ToneWarn}
	}
}
