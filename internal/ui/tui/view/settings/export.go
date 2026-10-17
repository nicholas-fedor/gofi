// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// ExportedMsg reports the export of the theme under the cursor, which the caller reports in a
// toast whether the view still shows or not.
type ExportedMsg struct {
	// Err is why the theme was not written, or nil.
	Err error
	// Name is the theme's name.
	Name string
	// Path is where the theme went.
	Path string
}

// Export writes the theme under the cursor as gofi TOML, outside the update loop, unless the view
// has nothing to write themes with.
//
// Returns:
//   - tea.Cmd: the export, which delivers an [ExportedMsg], or nil when the list is empty or the
//     view has nothing to write themes with.
func (s *State) Export() tea.Cmd {
	exporter := s.deps.Exporter
	if exporter == nil {
		return nil
	}

	th, ok := s.Current()
	if !ok {
		return nil
	}

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		path, err := exporter.ExportTheme(ctx, th)

		return ExportedMsg{Err: err, Name: th.Name, Path: path}
	})
}
