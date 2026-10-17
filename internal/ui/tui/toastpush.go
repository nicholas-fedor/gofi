// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// Toast copy, from the notifications and toast component boards. It is fixed, and never the
// text of an error, which the log holds.
const (
	// toastPlayTitle reports a track or a station that would not play, or a queue change the
	// controller refused. For an entry that would not play, the entry's title follows it.
	toastPlayTitle = "Could not play"
	// toastAlbumTitle reports an album whose tracks would not load for play or add.
	toastAlbumTitle = "Could not load album"
	// toastPlaylistTitle reports a playlist whose videos would not load for play or add.
	toastPlaylistTitle = "Could not load playlist"
	// toastLogBody points at the log, which holds the error.
	toastLogBody = "Details in gofi.log"
	// toastDeviceTitle reports the audio device failing.
	toastDeviceTitle = "Audio device unavailable"
	// toastDeviceBody points at gofi doctor, which checks the audio device. The boards show a
	// cause before it, as in ALSA: device busy · run gofi doctor, but the audio output reports
	// its failures as text alone, naming neither the backend nor a cause the toast could state
	// in fixed copy, so the body is the advice alone.
	toastDeviceBody = "Run gofi doctor"
	// toastFFmpegTitle reports a track or a stream that needs ffmpeg, which is not installed.
	toastFFmpegTitle = "ffmpeg not installed"
	// toastFFmpegBody says how to fix a missing ffmpeg.
	toastFFmpegBody = "Install it, then run gofi doctor"
	// toastPlexTitle reports a Plex server whose account is not linked.
	toastPlexTitle = "Plex not linked"
	// toastSignInSuffix follows the name of a server that needs signing in to.
	toastSignInSuffix = " needs sign in"
	// toastSignInBody says where to sign in.
	toastSignInBody = "Open Sources to sign in"
)

// failed pushes the error toast for a failure, unless it is one that needs no toast.
//
// Parameters:
//   - err: the failure, such as a refused controller call or a track that would not open.
//   - title: the title for a failure that is neither the audio device's nor ffmpeg's, such as
//     toastPlayTitle.
//
// Returns:
//   - tea.Cmd: nil, since an error toast stays until it is dismissed or replaced.
func (m *Model) failed(err error, title string) tea.Cmd {
	title, body, ok := failureToast(err, title)
	if !ok {
		return nil
	}

	return m.view.toasts.push(toastError, title, body)
}

// signInToasts pushes a warning for each server that needs signing in to and did not before,
// such as one whose token was refused, or for each that needs it from the start.
//
// Parameters:
//   - before: the sources as they were listed before, or nil to warn of every server that
//     needs signing in to.
//
// Returns:
//   - tea.Cmd: the timers of the warnings, or nil when none was pushed.
func (m *Model) signInToasts(before []menuEntry) tea.Cmd {
	was := make(map[string]Status, len(before))
	for _, entry := range before {
		was[entry.key] = entry.status
	}

	all := m.lineup.all()
	cmds := make([]tea.Cmd, 0, len(all))

	for i := range all {
		if all[i].Status != StatusSignIn || was[all[i].Key] == StatusSignIn {
			continue
		}

		cmds = append(cmds, m.view.toasts.push(toastWarning, signInTitle(&all[i]), toastSignInBody))
	}

	return tea.Batch(cmds...)
}

// failureToast returns the title and the body of the toast for a failure. Failures the user
// caused or can see without a toast get none: seeking with nothing playing or in a track that
// cannot seek, a seek the next track overtook, a queue entry that went away before the call
// reached it, which the next snapshot shows, a closing controller and a canceled request. An
// entry that would not play is named after toastPlayTitle, as in Could not play Angel, from its
// queue item's title rather than from the error's text, and the toast cuts it to fit.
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
func failureToast(err error, title string) (head, body string, ok bool) {
	switch {
	case err == nil, errors.Is(err, playback.ErrNothingPlaying), errors.Is(err, audio.ErrNotSeekable),
		errors.Is(err, audio.ErrNotCurrent), errors.Is(err, playback.ErrNotFound), errors.Is(err, playback.ErrClosed),
		errors.Is(err, context.Canceled):
		return "", "", false
	case errors.Is(err, audio.ErrDevice):
		return toastDeviceTitle, toastDeviceBody, true
	case errors.Is(err, audio.ErrNeedsFFmpeg):
		return toastFFmpegTitle, toastFFmpegBody, true
	default:
		if failure, named := errors.AsType[*playback.PlayError](err); named && title == toastPlayTitle {
			title += " " + failure.Title
		}

		return title, toastLogBody, true
	}
}

// signInTitle returns the title of the warning for a server that needs signing in to: Plex is
// not linked, and any other server needs sign in.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - string: the title.
func signInTitle(src *Source) string {
	if src.Kind == accounts.KindPlex {
		return toastPlexTitle
	}

	return src.Name + toastSignInSuffix
}
