// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Toast copy, from the notifications and toast component boards, for a server that needs signing
// in to.
const (
	// notLinkedSuffix follows the label of a kind that signs in by linking, such as Plex.
	//
	// It says a server of the kind is no longer linked.
	notLinkedSuffix = " not linked"
	// SignInSuffix follows the name of a server that needs signing in to.
	SignInSuffix = " needs sign in"
	// SignInBody says where to sign in.
	SignInBody = "Open Sources to sign in"
)

// Fail pushes the error toast for a failure, unless it is one that needs no toast, as
// [ask.Failure] tells them apart.
//
// Parameters:
//   - err: the failure, such as a refused controller call or a track that would not open.
//   - title: the title for a failure that is neither the audio device's nor ffmpeg's, such as
//     [ask.PlayTitle].
//
// Returns:
//   - tea.Cmd: nil, since an error toast stays until it is dismissed or replaced.
func (s *Stack) Fail(err error, title string) tea.Cmd {
	title, body, ok := ask.Failure(err, title)
	if !ok {
		return nil
	}

	return s.Push(ask.Error, title, body)
}

// FailBrief pushes the error toast for a failure as Fail does, but the toast clears after a
// warning's time. It suits a failure the user moves past at once, such as a station that would
// not play while the user switches through stations. So the errors do not pile up.
//
// Parameters:
//   - err: the failure.
//   - title: the title for a failure that is neither the audio device's nor ffmpeg's, such as
//     [ask.PlayTitle].
//
// Returns:
//   - tea.Cmd: the timer that delivers a TickMsg once the toast's time is up, or nil for a
//     failure that needs no toast.
func (s *Stack) FailBrief(err error, title string) tea.Cmd {
	title, body, ok := ask.Failure(err, title)
	if !ok {
		return nil
	}

	return s.show(ask.Error, title, body, warningTimeout)
}

// PlayFailed pushes the toast of a snapshot's playback error.
//
// The failure of stations alone clears after its timer, so switching through stations that would
// not play leaves no stack of errors. Any other failure stays until it is dismissed or replaced.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil.
func (s *Stack) PlayFailed(st *playback.State) tea.Cmd {
	if _, alone := stations.Failed(st); alone {
		return s.FailBrief(st.Err, ask.PlayTitle)
	}

	return s.Fail(st.Err, ask.PlayTitle)
}

// NotLinkedTitle returns the title of the warning for a server that is no longer linked, as a
// Plex server can be.
//
// Parameters:
//   - label: the label of the server's kind, such as Plex.
//
// Returns:
//   - string: the title, such as Plex not linked.
func NotLinkedTitle(label string) string {
	return label + notLinkedSuffix
}

// SignInTitle returns the title of the warning for a server that needs signing in to.
//
// Parameters:
//   - name: what the sidebar calls the server.
//
// Returns:
//   - string: the title, such as attic needs sign in.
func SignInTitle(name string) string {
	return name + SignInSuffix
}
