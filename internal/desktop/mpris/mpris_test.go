// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mpris

import (
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
)

// TestMediaControlsName covers the name the log gives the media controls.
func TestMediaControlsName(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	assert.Equal(t, "media controls", New(nil, playbackmocks.NewMockTransport(t), nil, nil, nil, nil, &log).Name())
}
