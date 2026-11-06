// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// dialogSpec opens the dialog a view's message asks for, and reports whether the message was such
// an ask.
type dialogSpec func(m *Model, msg tea.Msg) (tea.Cmd, bool)

// dialogSpecs returns the dialogs the views ask the TUI for, each by the asks it answers.
//
// Returns:
//   - []dialogSpec: the dialogs.
func dialogSpecs() []dialogSpec {
	return []dialogSpec{
		(*Model).playlistNameAsk, (*Model).stationAsk, (*Model).sourceAsk, (*Model).folderAsk,
		(*Model).scrobbleAsk, (*Model).themeAsk,
	}
}

// dialogAsk opens the dialog a view's message asks for.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
//   - bool: whether the message asked for a dialog.
func (m *Model) dialogAsk(msg tea.Msg) (tea.Cmd, bool) {
	for _, spec := range dialogSpecs() {
		if cmd, ok := spec(m, msg); ok {
			return cmd, true
		}
	}

	return nil, false
}
