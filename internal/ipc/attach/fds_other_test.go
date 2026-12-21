// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !unix

package attach

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCanAttach covers the systems that cannot pass a terminal over the socket, which neither send
// nor receive one.
func TestCanAttach(t *testing.T) {
	t.Parallel()

	assert.False(t, CanAttach())
	require.ErrorIs(t, sendTerminal(nil, nil, nil), errNoTerminal)

	_, _, err := receiveTerminal(nil)
	require.ErrorIs(t, err, errNoTerminal)
}
