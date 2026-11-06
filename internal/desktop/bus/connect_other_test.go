// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package bus

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestConnect covers a system without the Linux desktop integrations reaching no bus.
func TestConnect(t *testing.T) {
	t.Parallel()

	require.False(t, Supported)

	_, err := Connect(t.Context())
	require.ErrorIs(t, err, ErrUnreachable)
}
