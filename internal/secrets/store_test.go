// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestItem covers item names for source fields and the item names and value sizes the item check
// refuses.
func TestItem(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "source/3/token", Item(3, "token"))
	require.NoError(t, checkItem(Item(3, "token"), New("x")))

	for _, bad := range []string{"", "Source/1", "source//1", "source/1/", "a b", "../x"} {
		require.ErrorIs(t, checkItem(bad, Secret{}), ErrBadItem, bad)
	}

	require.NoError(t, checkItem("x", New(strings.Repeat("a", maxValue))))
	require.ErrorIs(t, checkItem("x", New(strings.Repeat("a", maxValue+1))), ErrTooLarge)
}
