// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package notify

import (
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings/mocks"
)

// TestRunOther covers the systems without desktop notifications, where Run returns at once and
// Probe says so.
func TestRunOther(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	require.NoError(t, New(nil, mocks.NewMockReader(t), &log).Run(t.Context(), make(chan playback.State)))

	_, err := Probe(t.Context())
	require.ErrorIs(t, err, ErrUnsupported)
}
