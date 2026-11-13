// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Scrobbling copy, from the notifications and now playing boards.
const (
	// toastQueuedOne is the title of the toast for one queued play.
	toastQueuedOne = "1 scrobble queued"
	// toastQueuedMany follows the count in the title of the toast for several queued plays, as
	// in 3 scrobbles queued.
	toastQueuedMany = " scrobbles queued"
	// toastSentBefore comes before the service's name in the body of the toast.
	toastSentBefore = "Sent when "
	// toastSentAfter follows the service's name in the body of the toast.
	toastSentAfter = " is reachable"
	// toastRefusedAfter follows the service's name in the title of the toast of a refused sign-in.
	toastRefusedAfter = " refused the sign-in"
	// toastSignInAgain is the body of the toast of a refused sign-in.
	toastSignInAgain = "Open Settings › Scrobbling to sign in again"
)

// scrobbled keeps the scrobbler's latest report, and toasts what it tells the user of, as
// [scrobble.Reports.Take] picks it: an info toast with the count of the plays waiting for a failing
// service, and a warning toast for a service that refused the sign-in, after which the Settings
// view reads the links again.
//
// Parameters:
//   - msg: the report.
//
// Returns:
//   - tea.Cmd: the timers of the toasts and the read of the links, or nil when none is needed.
func (m *Model) scrobbled(msg *live.ScrobbleMsg) tea.Cmd {
	report := scrobble.Report(*msg)
	told := m.view.scrobble.Take(&report)
	cmds := make([]tea.Cmd, 0, len(told)+1)

	for _, notice := range told {
		name := scrobble.LabelOf(notice.Service)

		if notice.Refused {
			cmds = append(cmds, scrobbleChanged(),
				m.view.toasts.Push(ask.Warning, name+toastRefusedAfter, toastSignInAgain))

			continue
		}

		cmds = append(cmds, m.view.toasts.Push(ask.Info, queuedTitle(notice.Queued),
			toastSentBefore+name+toastSentAfter))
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

// scrobbleChanged returns the command that tells the Settings view a service was linked or
// unlinked.
//
// Returns:
//   - tea.Cmd: the command, which delivers an [ask.ScrobbleChangedMsg].
func scrobbleChanged() tea.Cmd {
	return func() tea.Msg { return ask.ScrobbleChangedMsg{} }
}
