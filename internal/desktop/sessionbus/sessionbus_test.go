// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sessionbus

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestErrUnreachable covers a session without a bus marking an integration unavailable, so its
// supervisor leaves it off instead of retrying.
func TestErrUnreachable(t *testing.T) {
	t.Parallel()

	assert.ErrorIs(t, fmt.Errorf("notifications: %w", ErrUnreachable), followers.ErrUnavailable)
}
