// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCalls covers the start's and the wait's outcomes naming the dialog that asked and the
// call's number.
func TestCalls(t *testing.T) {
	t.Parallel()

	d := New(Deps{Parent: t.Context(), Linker: nil, Run: nil})

	owner, gen := startedMsg{err: nil, flow: nil, page: "", owner: d, gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)

	owner, gen = linkedMsg{err: nil, owner: d, user: "", gen: 4}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(4), gen)
}
