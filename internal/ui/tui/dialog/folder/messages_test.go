// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCheckedCall covers a check's outcome naming the dialog that asked and the check's number.
func TestCheckedCall(t *testing.T) {
	t.Parallel()

	d := New(Deps{Check: nil, Keep: nil, Run: nil})

	owner, gen := checkedMsg{err: nil, owner: d, root: "", gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)
}
