// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/settings/mocks"
)

// TestNotifierName covers the name the log gives the notifications.
func TestNotifierName(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	assert.Equal(t, "notifications", New(nil, mocks.NewMockReader(t), &log).Name())
}
