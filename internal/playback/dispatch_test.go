// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClosedController covers that a stopped controller closes subscriptions and stops the device,
// and rejects further calls with ErrClosed.
func TestClosedController(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	require.NoError(t, h.c.Play(t.Context(), items("a"), 0))

	states, err := h.c.Subscribe(t.Context())
	require.NoError(t, err)

	h.stop()

	for range states {
	}

	require.ErrorIs(t, h.c.Next(t.Context()), ErrClosed)
	_, err = h.c.State(t.Context())
	require.ErrorIs(t, err, ErrClosed)
	assert.False(t, h.sink.Playing())
}

// TestCanceledCaller covers that a call with a canceled context returns context.Canceled.
func TestCanceledCaller(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, h.c.Stop(ctx), context.Canceled)
}
