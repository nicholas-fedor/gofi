// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
)

// signInToasts pushes a warning for each server that needs signing in to and did not before, such
// as one whose token was refused. It also warns of each server that needs it from the start.
//
// Parameters:
//   - before: the sources as they were listed before, or nil to warn of every server that
//     needs signing in to.
//
// Returns:
//   - tea.Cmd: the timers of the warnings, or nil when none was pushed.
func (m *Model) signInToasts(before []sourcelist.Choice) tea.Cmd {
	signIns := m.follower.NewSignIns(before)
	cmds := make([]tea.Cmd, 0, len(signIns))

	for i := range signIns {
		title := toast.SignInTitle(signIns[i].Kind, signIns[i].Name)

		cmds = append(cmds, m.view.toasts.Push(ask.Warning, title, toast.SignInBody))
	}

	return tea.Batch(cmds...)
}

// playToast pushes the toast of a snapshot's playback error. The failure of stations alone
// clears after its timer, so switching through stations that would not play leaves no stack of
// errors. Any other failure stays until it is dismissed or replaced.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil.
func (m *Model) playToast(st *playback.State) tea.Cmd {
	if _, alone := stations.Failed(st); alone {
		return m.view.toasts.FailBrief(st.Err, ask.PlayTitle)
	}

	return m.view.toasts.Fail(st.Err, ask.PlayTitle)
}
