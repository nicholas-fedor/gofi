// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	tea "charm.land/bubbletea/v2"
)

// Pressed hands the TUI a key and returns the message the command it starts delivers.
//
// The TUI is not handed that message, so nothing the message leads to runs.
//
// Parameters:
//   - key: the key's name, as [Rig.Press] takes it.
//
// Returns:
//   - tea.Msg: the message, or nil when the key starts no command or its command delivers none.
//
//nolint:ireturn // A command delivers a message of any type.
func (r *Rig) Pressed(key string) tea.Msg {
	r.tb.Helper()

	cmd := r.Update(r.Key(key))
	if cmd == nil {
		return nil
	}

	return cmd()
}
