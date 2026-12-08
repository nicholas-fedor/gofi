// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package bus

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestConnect covers a connect failing on a system without the Linux desktop integrations.
//
// The failure marks the integrations unavailable. Their supervisors then leave them off.
func TestConnect(t *testing.T) {
	t.Parallel()

	require.False(t, Supported)

	_, err := Connect(t.Context())
	require.ErrorIs(t, err, errUnreachable)
	require.ErrorIs(t, err, followers.ErrUnavailable)
}
