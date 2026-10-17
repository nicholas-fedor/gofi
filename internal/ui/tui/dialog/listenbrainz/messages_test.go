// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLinkedCall covers a link's outcome naming the dialog that asked and the link's number.
func TestLinkedCall(t *testing.T) {
	t.Parallel()

	d := New(Deps{Linker: nil, Run: nil})

	owner, gen := linkedMsg{err: nil, owner: d, gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)
}
