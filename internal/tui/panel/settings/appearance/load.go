// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Export writes the theme under the cursor as gofi TOML, outside the update loop, unless the view
// has nothing to write themes with.
//
// Returns:
//   - tea.Cmd: the export, which delivers an [ask.ThemeExportedMsg], or nil when the list is empty or the
//     view has nothing to write themes with.
func (s *State) Export() tea.Cmd {
	exporter := s.exporter
	if exporter == nil {
		return nil
	}

	th, ok := s.Current()
	if !ok {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		path, err := exporter.ExportTheme(ctx, th)

		return ask.ThemeExportedMsg{Err: err, Name: th.Name, Path: path}
	})
}
