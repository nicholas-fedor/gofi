// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Spec returns the spec of the theme editor, which opens on a copy of a theme, or on the theme
// itself for an edit in place, as a view asks. It opens nothing while gofi has nothing to keep
// themes with. Its outcome lands with the TUI, whose themes it changes.
//
// Parameters:
//   - keeper: keeps the theme saved, or nil.
//   - paint: repaints the screen, which paints in the draft while the editor is open.
//   - themes: returns the themes the TUI paints with, whose names a new theme may not take.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(keeper Keeper, paint func(), themes func() []*theme.Theme) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(ask.EditThemeMsg)
			switch {
			case !ok:
				return nil, nil, false
			case keeper == nil:
				return nil, nil, true
			}

			deps := Deps{Keeper: keeper, Run: rt.Run, Paint: paint}
			if asked.InPlace {
				return NewEdit(deps, asked.Theme, themes()), nil, true
			}

			return New(deps, asked.Theme, themes()), nil, true
		},
		Land: nil,
	}
}
