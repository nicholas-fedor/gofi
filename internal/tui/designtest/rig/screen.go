// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	tea "charm.land/bubbletea/v2"
)

// Init returns the command the TUI starts with, as the program asks for it before the first
// message, without running it.
//
// A test reads from it whether the TUI asks the terminal for anything as it starts, such as its
// background.
//
// Returns:
//   - tea.Cmd: the command, or nil.
func (r *Rig) Init() tea.Cmd {
	return r.model.Init()
}
