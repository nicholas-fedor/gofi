// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// register makes a view the part of a tab.
//
// Parameters:
//   - t: the tab.
//   - part: the tab's view.
func (vw *view) register(t tab, part tuiview.View) {
	for i := range vw.tabs {
		if vw.tabs[i].kind == t {
			vw.tabs[i].part = part
		}
	}
}

// partsMsg offers a message to each tab's part in turn, until one takes it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the part that took it starts, or nil.
//   - bool: whether a part took the message.
func (vw *view) partsMsg(msg tea.Msg) (tea.Cmd, bool) {
	for i := range vw.tabs {
		if part := vw.tabs[i].part; part != nil {
			if cmd, ok := part.Update(msg); ok {
				return cmd, true
			}
		}
	}

	return nil, false
}

// resizeParts fits each tab's part to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - tea.Cmd: the commands the parts start, such as loading pages a larger list shows, or nil.
func (vw *view) resizeParts(area layout.Rect) tea.Cmd {
	var cmds []tea.Cmd

	for i := range vw.tabs {
		if part := vw.tabs[i].part; part != nil {
			cmds = append(cmds, part.Resize(area))
		}
	}

	return tea.Batch(cmds...)
}
