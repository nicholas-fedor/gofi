// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSavedCall covers a save's outcome naming the dialog that asked and the save's number.
func TestSavedCall(t *testing.T) {
	t.Parallel()

	d := NewCreate(Deps{Save: nil, Done: nil, Run: nil})

	owner, gen := savedMsg{err: nil, owner: d, name: "", gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)
}
