// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	playqueue "github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// controller is a playback controller whose snapshots the test sends.
type controller struct {
	// states is the subscription, which the test closes to stop the scrobbler.
	states chan playback.State
	// err is what Subscribe fails with, or nil.
	err error
}

// errSubscribe is the failure of a controller that takes no subscribers.
var errSubscribe = errors.New("controller closed")

// Subscribe returns the test's channel.
//
// Returns:
//   - <-chan playback.State: the snapshots, or nil with err.
//   - error: err.
func (c *controller) Subscribe(context.Context) (<-chan playback.State, error) {
	if c.err != nil {
		return nil, c.err
	}

	return c.states, nil
}

// TestRunSubscribeFails covers a controller that takes no subscribers.
func TestRunSubscribeFails(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)

	err := Run(t.Context(), &controller{states: nil, err: errSubscribe}, r.deps)
	require.ErrorIs(t, err, errSubscribe)
}

// TestRun covers a play from start to end through the scrobbler. Both services hear of it as
// playing now. It counts after 30 s of a 40 s track, and both record it at the time it started.
// Closing the subscription stops the scrobbler.
func TestRun(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, lb, fm)
		ctrl := &controller{states: make(chan playback.State), err: nil}
		done := make(chan error, 1)

		go func() { done <- Run(t.Context(), ctrl, r.deps) }()

		started := time.Now()
		st := playback.State{
			Queue: []playqueue.Entry{entry(1, "Teardrop", 40*time.Second)}, Current: 1,
			Status: playback.StatusPlaying, Volume: 1,
		}

		for range 31 {
			ctrl.states <- st

			time.Sleep(time.Second)

			st.Position += time.Second
		}

		synctest.Wait()
		close(ctrl.states)
		require.NoError(t, <-done)

		got := lb.Submissions()
		require.Len(t, got, 2)
		assert.Equal(t, "playing_now", got[0].Type)
		assert.Equal(t, "single", got[1].Type)
		assert.Equal(t, started.Unix(), got[1].Listens[0].At, "the listen keeps when it started")

		require.Len(t, fm.Playing(), 1)
		require.Len(t, fm.Scrobbles(), 1)
		assert.Equal(t, strconv.FormatInt(started.Unix(), 10), fm.Scrobbles()[0].Timestamp)
		assert.Zero(t, r.queued(t, ListenBrainz)+r.queued(t, Lastfm))
	})
}

// TestRunCanceled covers canceling the scrobbler, which returns while the subscription stays
// open.
func TestRunCanceled(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	ctx, cancel := context.WithCancel(t.Context())
	ctrl := &controller{states: make(chan playback.State), err: nil}
	done := make(chan error, 1)

	go func() { done <- Run(ctx, ctrl, r.deps) }()

	cancel()
	require.NoError(t, <-done)
}
