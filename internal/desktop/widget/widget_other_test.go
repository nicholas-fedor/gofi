// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package widget

import (
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/widget/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestRunOther covers the systems without the widget, where Run returns at once and never
// touches the controller.
func TestRunOther(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	require.NoError(t, New(nil, mocks.NewMockController(t), nil, nil, &log).Run(t.Context(), make(chan playback.State)))
}
