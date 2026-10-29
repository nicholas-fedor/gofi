// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// scrobbleStatusMsg delivers the scrobbler's latest report.
type scrobbleStatusMsg scrobble.Report

// scrobbleState is what the TUI keeps of the scrobbler's reports. It keeps the latest one, which
// the Now playing view's Scrobble row shows. It also keeps the services whose queued plays a toast
// reported in the stretch they fail.
type scrobbleState struct {
	// toasted holds the services whose queued plays a toast reported since they began to fail.
	toasted map[string]bool
	// report is the scrobbler's latest report, or the zero report before the first one.
	report scrobble.Report
}

// Scrobbling copy, from the notifications and now playing boards.
const (
	// lastfmName names Last.fm.
	lastfmName = "Last.fm"
	// listenBrainzName names ListenBrainz.
	listenBrainzName = "ListenBrainz"
	// toastQueuedOne is the title of the toast for one queued play.
	toastQueuedOne = "1 scrobble queued"
	// toastQueuedMany follows the count in the title of the toast for several queued plays, as
	// in 3 scrobbles queued.
	toastQueuedMany = " scrobbles queued"
	// toastSentBefore comes before the service's name in the body of the toast.
	toastSentBefore = "Sent when "
	// toastSentAfter follows the service's name in the body of the toast.
	toastSentAfter = " is reachable"
)

// newScrobbleState returns the state before the first report: no service linked, and no toast.
//
// Returns:
//   - scrobbleState: the state.
func newScrobbleState() scrobbleState {
	return scrobbleState{
		toasted: map[string]bool{}, report: scrobble.Report{Stream: "", Services: nil, Entry: 0},
	}
}

// Report returns the scrobbler's latest report, which the Settings view's Scrobbling section
// counts the queued plays from.
//
// Returns:
//   - scrobble.Report: the report, or the zero report before the first one.
func (s *scrobbleState) Report() scrobble.Report {
	return s.report
}

// scrobbled keeps the scrobbler's latest report. It pushes the info toast of each service that
// fails while plays wait for it, once in each stretch it fails. A service that works again toasts
// again the next time it fails with plays waiting. The count is the scrobbler's.
//
// Parameters:
//   - msg: the report.
//
// Returns:
//   - tea.Cmd: the timers of the toasts, or nil when none was pushed.
func (m *Model) scrobbled(msg *scrobbleStatusMsg) tea.Cmd {
	state := &m.view.scrobble

	state.report = scrobble.Report(*msg)
	state.report.Services = slices.Clone(msg.Services)

	cmds := make([]tea.Cmd, 0, len(state.report.Services))

	for i := range state.report.Services {
		service := &state.report.Services[i]

		switch {
		case !service.Failing:
			delete(state.toasted, service.Service)
		case service.Queued > 0 && service.Linked && service.On && !state.toasted[service.Service]:
			state.toasted[service.Service] = true

			cmds = append(cmds, m.view.toasts.Push(toast.Info, queuedTitle(service.Queued),
				toastSentBefore+scrobbleName(service.Service)+toastSentAfter))
		default:
			// A failing service already toasted, or one with nothing waiting, toasts nothing.
		}
	}

	return tea.Batch(cmds...)
}

// queuedTitle returns the title of the toast for queued plays, such as 3 scrobbles queued.
//
// Parameters:
//   - queued: how many plays wait.
//
// Returns:
//   - string: the title.
func queuedTitle(queued int) string {
	if queued == 1 {
		return toastQueuedOne
	}

	return strconv.Itoa(queued) + toastQueuedMany
}

// scrobbleName names a scrobbling service as the boards do.
//
// Parameters:
//   - service: the service, such as [scrobble.Lastfm].
//
// Returns:
//   - string: the name, such as Last.fm.
func scrobbleName(service string) string {
	switch service {
	case scrobble.Lastfm:
		return lastfmName
	case scrobble.ListenBrainz:
		return listenBrainzName
	default:
		// The scrobbler reports no other service.
		return service
	}
}
