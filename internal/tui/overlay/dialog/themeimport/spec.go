// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Spec returns the spec of the Import theme dialog, which opens as a view asks, unless gofi has
// nothing to import themes with. Its outcome lands with the TUI, whose themes it changes.
//
// Parameters:
//   - keeper: reads the file and keeps the theme, or nil.
//   - themes: returns the themes the TUI paints with, whose names an imported theme may not take.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(keeper Keeper, themes func() []*theme.Theme) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			if _, ok := msg.(ask.ImportThemeMsg); !ok {
				return nil, nil, false
			}

			if keeper == nil {
				return nil, nil, true
			}

			return New(Deps{Keeper: keeper, Run: rt.Run}, slices.Clone(themes())), nil, true
		},
		Land: nil,
	}
}
