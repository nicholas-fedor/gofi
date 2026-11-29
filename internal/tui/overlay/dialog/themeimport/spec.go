// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Spec returns the spec of the Import theme dialog, which opens as a view asks, unless gofi has
// nothing to import themes with. Its outcome lands with the TUI, whose themes it changes.
//
// Parameters:
//   - keeper: keeps the theme, or nil.
//   - read: reads the file, as [importer.ReadTheme] does, or nil.
//   - themes: returns the themes the TUI paints with, whose names an imported theme may not take.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(
	keeper Keeper,
	read func(ctx context.Context, path string, taken []*theme.Theme) (*importer.Imported, error),
	themes func() []*theme.Theme,
) dialog.Spec {
	return dialog.Spec{
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			if _, ok := msg.(ask.ImportThemeMsg); !ok {
				return nil, nil, false
			}

			if keeper == nil || read == nil {
				return nil, nil, true
			}

			return newImportTheme(deps{Keeper: keeper, Read: read, Run: rt.Run}, slices.Clone(themes())), nil, true
		},
		Land:  nil,
		Stray: nil,
	}
}
