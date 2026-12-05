// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Spec returns the spec of the dialog of a track's details, which an [ask.DetailsMsg] opens. The
// dialog counts the track's plays as it opens, and counts that land once it closed are dropped.
//
// Parameters:
//   - deps: what the dialog counts the plays with.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(deps Deps) dialog.Spec {
	return dialog.Spec{
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(ask.DetailsMsg)
			if !ok {
				return nil, nil, false
			}

			return newDialog(&asked, rt.Now), count(rt.Run, deps, asked.Track), true
		},
		Land: nil,
		Stray: func(msg tea.Msg, _ dialog.Dialog) bool {
			_, counted := msg.(countedMsg)

			return counted
		},
	}
}
