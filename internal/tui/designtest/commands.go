// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	tea "charm.land/bubbletea/v2"
)

// RunCmds runs a command and each command of a batch, and returns the messages they deliver.
//
// It leaves out nil messages. It runs no command a message leads to, so a test hands each message
// to the part under test itself.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages, in the order the batch holds their commands.
func RunCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg

		for _, each := range batch {
			msgs = append(msgs, RunCmds(each)...)
		}

		return msgs
	}

	if msg == nil {
		return nil
	}

	return []tea.Msg{msg}
}
