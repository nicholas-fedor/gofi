// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// Toast copy, from the notifications and toast component boards. It is fixed, and never the
// text of an error, which the log holds.
const (
	// PlayTitle reports a track or a station that would not play, or a queue change the
	// controller refused. For an entry that would not play, the entry's title follows it.
	PlayTitle = "Could not play"
	// AlbumTitle reports an album whose tracks would not load for play or add.
	AlbumTitle = "Could not load album"
	// PlaylistTitle reports a playlist whose videos would not load for play or add.
	PlaylistTitle = "Could not load playlist"
	// LogBody points at the log, which holds the error.
	LogBody = "Details in gofi.log"
	// DeviceTitle reports the audio device failing.
	DeviceTitle = "Audio device unavailable"
	// DeviceBody points at gofi doctor, which checks the audio device. The boards show a cause
	// before it, as in ALSA: device busy · run gofi doctor, but the audio output reports its
	// failures as text alone, naming neither the backend nor a cause the toast could state in
	// fixed copy, so the body is the advice alone.
	DeviceBody = "Run gofi doctor"
	// FFmpegTitle reports a track or a stream that needs ffmpeg, which is not installed.
	FFmpegTitle = "ffmpeg not installed"
	// FFmpegBody says how to fix a missing ffmpeg.
	FFmpegBody = "Install it, then run gofi doctor"
	// PlexTitle reports a Plex server whose account is not linked.
	PlexTitle = "Plex not linked"
	// SignInSuffix follows the name of a server that needs signing in to.
	SignInSuffix = " needs sign in"
	// SignInBody says where to sign in.
	SignInBody = "Open Sources to sign in"
)

// Fail pushes the error toast for a failure, unless it is one that needs no toast, as Failure
// tells them apart.
//
// Parameters:
//   - err: the failure, such as a refused controller call or a track that would not open.
//   - title: the title for a failure that is neither the audio device's nor ffmpeg's, such as
//     PlayTitle.
//
// Returns:
//   - tea.Cmd: nil, since an error toast stays until it is dismissed or replaced.
func (s *Stack) Fail(err error, title string) tea.Cmd {
	title, body, ok := Failure(err, title)
	if !ok {
		return nil
	}

	return s.Push(Error, title, body)
}

// FailBrief pushes the error toast for a failure as Fail does, but the toast clears after a
// warning's time. It suits a failure the user moves past at once, such as a station that would
// not play while the user switches through stations, so the errors do not pile up.
//
// Parameters:
//   - err: the failure.
//   - title: the title for a failure that is neither the audio device's nor ffmpeg's, such as
//     PlayTitle.
//
// Returns:
//   - tea.Cmd: the timer that delivers a TickMsg once the toast's time is up, or nil for a
//     failure that needs no toast.
func (s *Stack) FailBrief(err error, title string) tea.Cmd {
	title, body, ok := Failure(err, title)
	if !ok {
		return nil
	}

	return s.show(Error, title, body, warningTimeout)
}

// Failure returns the title and the body of the toast for a failure. Failures the user caused or
// can see without a toast get none: seeking with nothing playing or in a track that cannot seek,
// a seek the next track overtook, a queue entry that went away before the call reached it, which
// the next snapshot shows, a closing controller and a canceled request. An entry that would not
// play is named after PlayTitle, as in Could not play Angel, from its queue item's title rather
// than from the error's text, and the toast cuts it to fit.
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
	switch {
	case err == nil, errors.Is(err, playback.ErrNothingPlaying), errors.Is(err, media.ErrNotSeekable),
		errors.Is(err, audio.ErrNotCurrent), errors.Is(err, playback.ErrNotFound), errors.Is(err, playback.ErrClosed),
		errors.Is(err, context.Canceled):
		return "", "", false
	case errors.Is(err, output.ErrDevice):
		return DeviceTitle, DeviceBody, true
	case errors.Is(err, decode.ErrNeedsFFmpeg):
		return FFmpegTitle, FFmpegBody, true
	default:
		if failure, named := errors.AsType[*playback.PlayError](err); named && title == PlayTitle {
			title += " " + failure.Title
		}

		return title, LogBody, true
	}
}

// SignInTitle returns the title of the warning for a server that needs signing in to: Plex is
// not linked, and any other server needs sign in.
//
// Parameters:
//   - kind: the kind of server, such as plex or subsonic.
//   - name: what the sidebar calls the server.
//
// Returns:
//   - string: the title.
func SignInTitle(kind, name string) string {
	if kind == accounts.KindPlex {
		return PlexTitle
	}

	return name + SignInSuffix
}
