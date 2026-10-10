// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSubscribe covers that a subscriber gets the current state first, that a slow subscriber
// gets only the latest state, and that canceling the subscription closes its channel.
func TestSubscribe(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000})

	subCtx, cancelSub := context.WithCancel(ctx)
	states, err := h.c.Subscribe(subCtx)
	require.NoError(t, err)

	first := <-states
	assert.Equal(t, StatusStopped, first.Status)

	require.NoError(t, h.c.Play(ctx, items("a"), 0))
	// The open's result publishes too, so let it come before the snapshots are compared.
	h.settle(t)
	require.NoError(t, h.c.SetVolume(ctx, 0.5))

	latest, err := h.c.State(ctx)
	require.NoError(t, err)

	got := <-states
	assert.Equal(t, latest.Version, got.Version, "slow subscribers get only the latest state")
	assert.InDelta(t, 0.5, got.Volume, 0)

	// Nothing is published after the cancel, and the channel still closes.
	cancelSub()

	closed := make(chan struct{})

	go func() {
		for range states {
		}

		close(closed)
	}()

	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("a canceled subscription is not closed")
	}
}
