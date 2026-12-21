// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// flowMsg hands a message to the flows. They take the outcomes of their calls. While one of their
// dialogs shows in the compact or full layout, they also take every key press but ctrl+c and every
// paste. The open flow dialog takes them before the Welcome dialog under it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the flows took the message.
func (m *Model) flowMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.flowReply(msg); ok {
		return cmd, true
	}

	if !layout.Browses(layout.For(m.width, m.height)) {
		return nil, false
	}

	switch msg := msg.(type) {
	case tea.PasteMsg:
		return m.dialogs.Paste(msg.Content, m.width, m.height)
	case tea.KeyPressMsg:
		return m.dialogs.Key(msg.String(), msg.Text, m.width, m.height)
	default:
		return nil, false
	}
}

// flowOutcome takes in the outcomes that change the model whether their dialog still shows or not.
// Those are the sources' changes, the scan the first run started, and the outcomes the dialogs'
// specs and the theme dialogs land.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) flowOutcome(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.sourceOutcome(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case ask.ScannedMsg:
		return m.panel.LandScan(&msg), true
	default:
		if cmd, ok := m.dialogs.LandSpecs(msg); ok {
			return cmd, true
		}

		return m.themes.ThemeOutcome(msg)
	}
}

// sourceOutcome hands the Sources view the outcomes of the account dialog that change the sources,
// whether the dialog still shows or not. Those are a source added or signed in to again, and a
// source edited or renamed.
//
// A sign-in whose start arrives after its account dialog closed is closed.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) sourceOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg.(type) {
	case ask.ServerAddedMsg, ask.SourceEditedMsg, ask.SourceRenamedMsg:
		return m.panel.Tabs().Msg(panelview.TabSources, msg), true
	default:
		return nil, m.dialogs.Stray(msg)
	}
}

// flowReply takes in the outcomes of the flows' calls. Those are the ones that change the model
// whatever dialog shows, and the replies the open dialog and the Welcome dialog wait for.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was the flows'.
func (m *Model) flowReply(msg tea.Msg) (tea.Cmd, bool) {
	landed, ours := m.flowOutcome(msg)

	if cmd, ok := m.dialogs.Land(msg); ok {
		return tea.Batch(landed, cmd), true
	}

	return landed, ours
}
