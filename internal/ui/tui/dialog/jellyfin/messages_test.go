// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestStartedCall covers a start's outcome naming the dialog that asked and the call's number.
func TestStartedCall(t *testing.T) {
	t.Parallel()

	d := New(Deps{Parent: t.Context(), Adder: nil, Editor: nil, Run: nil})

	owner, gen := startedMsg{owner: d, gen: 4}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(4), gen)
}
