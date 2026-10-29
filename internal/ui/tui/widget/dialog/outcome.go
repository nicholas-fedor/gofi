// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import tea "charm.land/bubbletea/v2"

// Outcome is the outcome of one of a dialog's calls, which names the dialog and the call.
type Outcome interface {
	// Call returns the dialog that asked and the call's number in it.
	Call() (any, uint64)
}

// Claim reports how a dialog takes a message:
//   - as the outcome of the call it waits for.
//   - as an outcome of its own that it does not wait for, which it drops.
//   - as no outcome of its own.
//
// Every [Outcome] names the dialog that asked and the call's number in it.
//
// Parameters:
//   - owner: the dialog.
//   - gen: the number of the call the dialog waits for.
//   - msg: the message.
//
// Returns:
//   - current: whether the message is the outcome of the call the dialog waits for.
//   - mine: whether the message is an outcome of one of the dialog's calls.
//
//nolint:nonamedreturns // Same-type returns need names.
func Claim(owner any, gen uint64, msg tea.Msg) (current, mine bool) {
	result, ok := msg.(Outcome)
	if !ok {
		return false, false
	}

	asked, of := result.Call()

	mine = asked != nil && asked == owner

	return mine && of == gen, mine
}
