// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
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
	// noYtdlpCopy says yt-dlp is not on the PATH, and what goes without it.
	noYtdlpCopy = ytdlpCopy + "not found · live streams and cookies need it"
	// brokenYtdlpCopy says yt-dlp is on the PATH but does not run.
	brokenYtdlpCopy = ytdlpCopy + "does not run"
	// tooNewCopy follows a runtime newer than yt-dlp supports.
	tooNewCopy = " too new"
	// seeDoctorCopy ends a line that gofi doctor says more about.
	seeDoctorCopy = "see gofi doctor"
)

// ytdlpStatus returns the status line of what the check of yt-dlp found.
//
// It names yt-dlp's version and the JavaScript runtime it uses. The line warns when yt-dlp does not
// run, when it finds no runtime, or when the runtime is newer than yt-dlp supports. A missing yt-dlp
// is a warning while the Browser cookies row is checked, and else a note.
//
// Returns:
//   - form.Status: the status line, such as "yt-dlp 2026.08.19 · deno 2.9.7".
func (f *Form) ytdlpStatus() form.Status {
	switch {
	case f.tools == nil:
		return form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}
	case f.tools.Health() == toolchain.Missing && f.cookies:
		return form.Status{Text: f.word(toolchain.ErrNoYtdlp).Text, Tone: form.ToneWarn}
	case f.tools.Health() == toolchain.Missing:
		return form.Status{Text: noYtdlpCopy, Tone: form.ToneNote}
	case f.tools.Ytdlp.Err != nil:
		return ytdlpWarning(brokenYtdlpCopy)
	default:
		return runtimeStatus(ytdlpCopy+f.tools.Ytdlp.Version+style.Separator, f.tools.Runtime())
	}
}

// runtimeStatus returns the status line of a yt-dlp that runs, by the JavaScript runtime it uses.
//
// Parameters:
//   - found: names yt-dlp before the runtime.
//   - used: the runtime, or nil for none.
//
// Returns:
//   - form.Status: the status line.
func runtimeStatus(found string, used *toolchain.Runtime) form.Status {
	switch {
	case used == nil:
		return ytdlpWarning(found + caption.NoRuntimeCopy)
	case used.TooNew():
		return ytdlpWarning(found + used.Name + " " + used.Version + tooNewCopy)
	default:
		return form.Status{Text: strings.TrimSpace(found + used.Name + " " + used.Version), Tone: form.ToneDone}
	}
}

// ytdlpWarning returns the status line of trouble with yt-dlp, which gofi doctor says more about.
//
// Parameters:
//   - trouble: the trouble.
//
// Returns:
//   - form.Status: the status line.
func ytdlpWarning(trouble string) form.Status {
	return form.Status{Text: trouble + style.Separator + seeDoctorCopy, Tone: form.ToneWarn}
}
