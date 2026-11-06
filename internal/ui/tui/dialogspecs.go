// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// dialogSpec opens the dialog a view's message asks for, and reports whether the message was such
// an ask.
type dialogSpec func(m *Model, msg tea.Msg) (tea.Cmd, bool)

// deleteCopy starts the delete dialog's title, before the playlist's name, and is its button.
const deleteCopy = "Delete"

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

// sourceAsk opens the account dialog the Sources view asks for: the add flow of the kind its add
// source menu picked, the sign-in flow of a server, or the edit of a source.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the flow or dialog starts as it opens, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) sourceAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case sourcesview.AddMsg:
		return m.openAddFlow(msg.Kind), true
	case signin.AgainMsg:
		return m.withSecrets(signInFlow(msg.Key)), true
	case sourcesview.EditAskMsg:
		return m.openEdit(msg.Key), true
	default:
		return nil, false
	}
}
