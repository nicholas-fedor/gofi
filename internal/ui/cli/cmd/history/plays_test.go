// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPlays covers counting plays in words, with thousands separated.
func TestPlays(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 play", plays(1))
	assert.Equal(t, "3 plays", plays(3))
	assert.Equal(t, "10,000 plays", plays(10000))
}
