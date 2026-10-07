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

// TestClosedController covers that a stopped controller closes subscriptions, stops the device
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

// TestRapidSkipsAreRaceFree skips and seeks while the device plays on another goroutine. Run
// with -race.
func TestRapidSkipsAreRaceFree(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	frames := map[string]int{"a": 2000, "b": 2000, "c": 2000, "d": 2000, "e": 2000}
	h := newHarness(t, frames)
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c", "d", "e"), 0))

	stop := make(chan struct{})

	var wg sync.WaitGroup

	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				h.sink.Advance(64)
			}
		}
	})

	for i := range 10 {
		require.NoError(t, h.c.Next(ctx))

		err := h.c.Seek(ctx, time.Duration(i)*50*time.Millisecond)
		if err != nil {
			require.ErrorIs(t, err, ErrNothingPlaying)
		}

		// The device goroutine can play through the whole queue, so there may be nothing left.
		err = h.c.Prev(ctx)
		if err != nil {
			require.ErrorIs(t, err, ErrNothingPlaying)
		}
	}

	close(stop)
	wg.Wait()

	st := h.settle(t)
	assert.Contains(t, []Status{StatusPlaying, StatusStopped}, st.Status)
}
