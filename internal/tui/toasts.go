// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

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
