// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package mpris

import (
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
)

// TestRunOther covers the systems without MPRIS, where Run returns at once and never touches the
// controller.
func TestRunOther(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	require.NoError(t, New(nil, playbackmocks.NewMockTransport(t), nil, nil, nil, nil, &log).Run(t.Context(), make(chan playback.State)))
}
