// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	tea "charm.land/bubbletea/v2"
)

// Key handles a key press while the Queue view shows. The view's keys are its cursor's, as
// [table.QueueCursor.Key] lists them. Every other key is left to the caller, such as the global
// playback keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
//   - bool: whether the key was the Queue view's to handle.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	return s.cursor.Key(key)
}
