// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// dismissFailedCopy says the first run's dismissal was not recorded, in the log.
const dismissFailedCopy = "could not keep the first run dismissed"

// Spec returns the spec of the first run's Welcome dialog, which opens as a view asks and counts
// the audio files of its folder as it opens. It opens nothing while gofi has no setup to keep the
// folders with. Its spec logs a dismissal that was not recorded, whether the dialog still shows
// or not.
//
// Parameters:
//   - deps: the folders' setup, the theme, and what previews and keeps.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(deps *Deps) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			if _, ok := msg.(ask.WelcomeMsg); !ok {
				return nil, nil, false
			}

			if deps.Setup == nil {
				return nil, nil, true
			}

			opened := New(rt, deps)
			count := opened.Count()

			return opened, count, true
		},
		Land: func(_ *view.Runtime, msg tea.Msg) (tea.Cmd, bool) {
			dismissed, ok := msg.(dismissedMsg)
			switch {
			case !ok:
				return nil, false
			case dismissed.err != nil:
				return ask.Ask(ask.LogMsg{Err: dismissed.err, Msg: dismissFailedCopy}), true
			default:
				return nil, true
			}
		},
	}
}
