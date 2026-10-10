// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import tea "charm.land/bubbletea/v2"

// claim reports how a dialog takes a message: as the outcome of the call it waits for, as an
// outcome of its own that it no longer waits for and drops, or as no outcome of its own. Every
// outcome names the dialog that asked and the call's number in it.
//
// Parameters:
//   - dialog: the dialog.
//   - gen: the number of the call the dialog waits for.
//   - msg: the message.
//
// Returns:
//   - current: whether the message is the outcome of the call the dialog waits for.
//   - mine: whether the message is an outcome of one of the dialog's calls.
//
//nolint:nonamedreturns // Same-type returns need names.
func claim(dialog any, gen uint64, msg tea.Msg) (current, mine bool) {
	owner, of := outcomeOf(msg)

	mine = owner != nil && owner == dialog

	return mine && of == gen, mine
}

// outcomeOf returns the dialog a call's outcome is for and the call's number in it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - any: the dialog, or nil for a message that is no dialog's outcome.
//   - uint64: the call's number.
func outcomeOf(msg tea.Msg) (any, uint64) {
	switch msg := msg.(type) {
	case serverAddedMsg:
		return msg.owner, msg.gen
	case stationAddedMsg:
		return msg.owner, msg.gen
	case subsonicTestedMsg:
		return msg.owner, msg.gen
	case jellyfinStartedMsg:
		return msg.owner, msg.gen
	case plexStartedMsg:
		return msg.owner, msg.gen
	case plexApprovedMsg:
		return msg.owner, msg.gen
	case plexTickMsg:
		return msg.owner, msg.gen
	default:
		return nil, 0
	}
}
