// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// dismissFailedCopy says the first run's dismissal was not recorded, in the log.
const dismissFailedCopy = "could not keep the first run dismissed"

// DepsFor returns the first run's dependencies over a base, which keep its dismissal and its theme
// in the settings passed in.
//
// Without settings, the first run keeps them for the session only, so it neither writes the
// dismissal nor keeps the theme.
//
// Parameters:
//   - base: the folders' setup, the folder offered, and what previews the theme.
//   - kept: the settings that keep the dismissal and the theme, or nil.
//   - keep: keeps a pick in kept.
//
// Returns:
//   - *Deps: the dependencies.
func DepsFor(base Deps, kept *settings.Settings, keep func(pick theme.Pick) tea.Cmd) *Deps {
	deps := base

	deps.Settings, deps.KeepTheme = nil, nil

	if kept != nil {
		deps.Settings, deps.KeepTheme = kept, keep
	}

	return &deps
}

// Spec returns the spec of the first run's Welcome dialog.
//
// The dialog opens as a view asks and counts the audio files of its folder as it opens. It opens
// nothing while gofi has no setup to keep the folders with. Its spec logs a dismissal that was not
// recorded, whether the dialog still shows or not.
//
// Parameters:
//   - deps: the folders' setup, the theme, and what previews and keeps.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(deps *Deps) dialog.Spec {
	return dialog.Spec{
		Stray: nil,
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			if _, ok := msg.(ask.WelcomeMsg); !ok {
				return nil, nil, false
			}

			if deps.Setup == nil {
				return nil, nil, true
			}

			opened := newFirstRun(rt, deps)
			counting := opened.startCount()

			return opened, counting, true
		},
		Land: func(_ *dialog.Runtime, msg tea.Msg) (tea.Cmd, bool) {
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
