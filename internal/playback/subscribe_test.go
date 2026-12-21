// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSubscribe covers that a subscriber gets the current state first, that a slow subscriber gets
// only the latest state, and that canceling the subscription closes its channel.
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

	// The controller publishes nothing after the cancel, and the channel still closes.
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

// TestSubscribeShutdown covers the controller stopping while some of its subscribers cancel. Every
// subscriber's channel closes, whether its cancel or the shutdown comes first, and the shutdown
// does not hang. It runs 20 times, so the cancels and the shutdown meet in different orders.
func TestSubscribeShutdown(t *testing.T) {
	t.Parallel()

	for range 20 {
		h := newHarness(t, map[string]int{"a": 1000})

		channels := make([]<-chan State, 0, 8)
		cancels := make([]context.CancelFunc, 0, 4)

		for i := range 8 {
			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)

			states, err := h.c.Subscribe(ctx)
			require.NoError(t, err)

			channels = append(channels, states)

			// Half the subscribers cancel as the controller stops, and the others wait for it.
			if i%2 == 0 {
				cancels = append(cancels, cancel)
			}
		}

		var wg sync.WaitGroup

		for _, cancel := range cancels {
			wg.Go(cancel)
		}

		wg.Go(h.stop)

		done := make(chan struct{})

		go func() {
			for _, states := range channels {
				for range states {
				}
			}

			wg.Wait()
			close(done)
		}()

		select {
		case <-done:
		case <-time.After(eventually):
			t.Fatal("a subscriber's channel stayed open, or the shutdown hung")
		}
	}
}
