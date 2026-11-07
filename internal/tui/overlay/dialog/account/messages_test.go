// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTestedCall covers a test's outcome naming the dialog that asked and the call's number.
func TestTestedCall(t *testing.T) {
	t.Parallel()

	d := New(Deps{Accounts: nil, Run: nil}, Subsonic())

	owner, gen := testedMsg{owner: d, gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)
}

// TestPastedCall covers a paste's outcome naming the dialog that asked and the paste's number.
func TestPastedCall(t *testing.T) {
	t.Parallel()

	d := New(Deps{Accounts: nil, Run: nil}, SoundCloud())

	owner, gen := pastedMsg{err: nil, owner: d, gen: 4}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(4), gen)
}
