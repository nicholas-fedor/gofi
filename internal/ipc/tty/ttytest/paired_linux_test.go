// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ttytest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPaired covers telling the two sides of one pseudo-terminal from the sides of two.
func TestPaired(t *testing.T) {
	t.Parallel()

	side, control := Open(t)
	otherSide, otherControl := Open(t)

	assert.True(t, paired(t, control, side))
	assert.True(t, paired(t, otherControl, otherSide))
	assert.False(t, paired(t, control, otherSide))
	assert.False(t, paired(t, otherControl, side))
}
