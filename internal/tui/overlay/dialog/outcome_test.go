// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

// fakeOutcome is the outcome of a call of the dialog that owner names.
type fakeOutcome struct {
	// owner is the dialog that asked.
	owner any
	// gen is the call's number.
	gen uint64
}

// The fake is an outcome.
var _ Outcome = fakeOutcome{owner: nil, gen: 0}

// Call returns the dialog that asked and the call's number.
func (o fakeOutcome) Call() (any, uint64) {
	return o.owner, o.gen
}

// TestClaim covers how a dialog takes messages:
//   - it takes the outcome of its own current call.
//   - it drops its own outcome of an earlier call.
//   - it leaves alone another dialog's outcome, an outcome of no dialog and a message that is no
//     outcome.
func TestClaim(t *testing.T) {
	t.Parallel()

	first, second := &fakeDialog{over: nil, gaps: nil, width: 1, height: 1}, &fakeDialog{
		over: nil, gaps: nil, width: 2, height: 2,
	}

	// tests lists each message, the dialog it is offered to, and how the dialog takes it.
	tests := []struct {
		// msg is the message.
		msg tea.Msg
		// owner is the dialog offered it.
		owner any
		// name names the case.
		name string
		// current reports whether the message is the dialog's current outcome.
		current bool
		// mine reports whether the message is one of the dialog's outcomes.
		mine bool
	}{
		{name: "current", msg: fakeOutcome{owner: first, gen: 2}, owner: first, current: true, mine: true},
		{name: "earlier call", msg: fakeOutcome{owner: first, gen: 1}, owner: first, current: false, mine: true},
		{name: "other dialog", msg: fakeOutcome{owner: second, gen: 2}, owner: first, current: false, mine: false},
		{name: "no dialog", msg: fakeOutcome{owner: nil, gen: 2}, owner: nil, current: false, mine: false},
		{name: "no outcome", msg: tea.KeyPressMsg{}, owner: first, current: false, mine: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			current, mine := Claim(tt.owner, 2, tt.msg)
			assert.Equal(t, tt.current, current)
			assert.Equal(t, tt.mine, mine)
		})
	}
}
