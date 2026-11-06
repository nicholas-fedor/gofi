// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mpris

import (
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/desktop/mpris/mocks"
)

// TestMediaControlsName covers the name the log gives the media controls.
func TestMediaControlsName(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	assert.Equal(t, "media controls", New(nil, mocks.NewMockPlayer(t), nil, nil, nil, &log).Name())
}
