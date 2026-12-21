// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queuetest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestEmpty covers the empty queue, which has no current item or queue to take.
func TestEmpty(t *testing.T) {
	t.Parallel()

	saved, err := Empty(t.Context())
	require.NoError(t, err)

	_, err = saved.Take(queue.PickCurrent)
	require.ErrorIs(t, err, queue.ErrNothingPlaying)

	_, err = saved.Take(queue.PickQueue)
	assert.ErrorIs(t, err, queue.ErrQueueEmpty)
}
