// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Kind is how serious a toast is. It sets the toast's mark, its color and how long it shows.
type Kind int

// ToastMsg asks the TUI to show a toast. A toast that tells of a failure has the failure in its
// Err field. The TUI logs it, and the log key or a click on the toast shows its entry.
type ToastMsg struct {
	// Err is the failure the toast tells of, or nil.
	Err error
	// Title is the toast's title.
	Title string
	// Body is the toast's body.
	Body string
	// Kind is how the toast shows, such as an error.
	Kind Kind
}

// The kinds of toast, from the toast component board.
const (
	// Info reports something that needs no action. It leaves after 4 seconds.
	Info Kind = iota + 1
	// Warning reports something the user may want to act on. It leaves after 8 seconds.
	Warning
	// Error reports a failure. It stays until it is dismissed or replaced.
	Error
)

// Toast copy, from the notifications and toast component boards. It is fixed and never the text
// of an error. The log records the error.
const (
	// PlayTitle reports a track or a station that would not play, or a queue change the
	// controller refused. For an entry that would not play, the entry's title follows it.
	PlayTitle = "Could not play"
	// AlbumTitle reports an album whose tracks would not load for play or add.
	AlbumTitle = "Could not load album"
	// PlaylistTitle reports a playlist whose videos would not load for play or add.
	PlaylistTitle = "Could not load playlist"
	// CopiedTitle reports text put on the clipboard. The text is the toast's body.
	CopiedTitle = "Copied"
	// logHint says how to show the failure's entry in the log. It follows the failure's cause in
	// the body of its toast.
	logHint = keymap.Log + " shows the log"
	// deviceTitle reports the audio device failing.
	deviceTitle = "Audio device unavailable"
	// deviceBody points at gofi doctor, which checks the audio device. The boards show a cause
	// before it, as in ALSA: device busy · run gofi doctor. But the audio output reports its
	// failures as text alone. It names neither the backend nor a cause the toast could state in
	// fixed copy, so the body is the advice alone.
	deviceBody = "Run gofi doctor"
	// ffmpegTitle reports a track or a stream that needs ffmpeg, which is not installed.
	ffmpegTitle = "ffmpeg not installed"
	// ffmpegBody says how to fix a missing ffmpeg.
	ffmpegBody = "Install it, then run gofi doctor"
)

// causeWords are how a toast words what went wrong, from the failure toasts legend. A failure of
// no kind gofi reads has no words.
var causeWords = map[cause.Kind]string{
	cause.Unknown:     "",
	cause.Lookup:      "Server name not found",
	cause.Refused:     "Connection refused",
	cause.Unreachable: "Network unreachable",
	cause.Timeout:     "Timed out",
	cause.Certificate: "Certificate not trusted",
	cause.SignIn:      "Sign-in refused",
	cause.Forbidden:   "Not allowed",
	cause.NotFound:    "Not on the server",
	cause.RateLimited: "Too many requests",
	cause.ServerError: "Server error",
	cause.Unavailable: "Not available",
	cause.MissingFile: "File not found",
	cause.Permission:  "Permission denied",
	cause.DiskFull:    "Disk full",
}

// Failure returns the title and the body of the toast for a failure, as [playback.Describe] tells
// what kind of trouble it is:
//   - none for a failure that needs no word.
//   - the audio device's and a missing ffmpeg's fixed copy.
//   - the caller's title over the failure's body for the rest, as [FailureBody] words it.
//
// An entry that would not play is named after PlayTitle, as in Could not play Angel. The name
// comes from its queue item's title rather than from the error's text, and the toast cuts it to
// fit.
//
// Parameters:
//   - err: the failure.
//   - title: the title for a failure that is neither the audio device's nor ffmpeg's.
//
// Returns:
//   - string: the title.
//   - string: the body.
//   - bool: whether the failure gets a toast.
//
//nolint:nonamedreturns // Same-type returns need names.
func Failure(err error, title string) (head, body string, ok bool) {
	trouble, failed := playback.Describe(err)

	switch trouble {
	case playback.TroubleNone:
		return "", "", false
	case playback.TroubleDevice:
		return deviceTitle, deviceBody, true
	case playback.TroubleFFmpeg:
		return ffmpegTitle, ffmpegBody, true
	default:
		if failed != nil && title == PlayTitle {
			title += " " + failed.Title
		}

		return title, FailureBody(err), true
	}
}

// FailureBody returns the body of a failure's toast: what went wrong, as [cause.Of] reads it, and
// how to show the failure's entry in the log. A failure of no kind gofi reads gets the hint alone.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - string: the body, such as Server name not found · L shows the log.
func FailureBody(err error) string {
	what := causeWords[cause.Of(err)]
	if what == "" {
		return logHint
	}

	return what + style.Separator + logHint
}
