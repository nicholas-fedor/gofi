// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// exportMsg asks the Appearance section to export the theme under the cursor, as its Export…
// button does.
type exportMsg struct{}

// Update takes in what the section asked of itself: the export of its context menu's Export….
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the export, or nil.
//   - bool: whether the message was the section's.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	if _, ok := msg.(exportMsg); ok {
		return s.export(), true
	}

	return nil, false
}

// export writes the theme under the cursor as gofi TOML, outside the update loop, unless the view
// has nothing to write themes with.
//
// Returns:
//   - tea.Cmd: the export, which delivers an [ask.ThemeExportedMsg], or nil when the list is empty or the
//     view has nothing to write themes with.
func (s *State) export() tea.Cmd {
	exporter := s.exporter
	if exporter == nil {
		return nil
	}

	th, ok := s.current()
	if !ok {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		path, err := exporter.ExportTheme(ctx, th)

		return ask.ThemeExportedMsg{Err: err, Name: th.Name, Path: path}
	})
}
