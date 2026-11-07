// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestSeeksCount covers the state's count of moves other than playing. A seek and a restart each
// count once. Playing on and a seek with nothing to seek count none.
func TestSeeksCount(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 10000})

	require.ErrorIs(t, h.c.Seek(ctx, time.Second), queue.ErrNothingPlaying)

	require.NoError(t, h.c.Play(ctx, items("a"), 0))
	assert.Zero(t, h.play(t, 100).Seeks, "playing on is no seek")

	require.NoError(t, h.c.Seek(ctx, 5*time.Second))
	assert.Equal(t, uint64(1), h.settle(t).Seeks)

	h.play(t, 100)
	require.NoError(t, h.c.Prev(ctx), "past 3 seconds, Prev restarts the track")

	st := h.settle(t)
	assert.Zero(t, st.Position)
	assert.Equal(t, uint64(2), st.Seeks)
}

// TestSeekAfterEngineMovedOn covers seeking in the heard track after the engine has already
// started decoding the next one. Seek reopens the heard track, and the next track still follows.
func TestSeekAfterEngineMovedOn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 100, "b": 1000})
	require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))

	// The engine has decoded past the end of a, but a is still being heard.
	st := h.play(t, 80)
	require.Equal(t, "a", current(&st))

	require.NoError(t, h.c.Seek(ctx, 20*time.Millisecond))

	st = h.settle(t)
	assert.Equal(t, "a", current(&st))
	assert.Equal(t, 20*time.Millisecond, st.Position)
	assert.Equal(t, "b", current(new(h.play(t, 100))))
}

// TestOpenErrors covers how a track that fails to open is handled. A manual play shows it in the
// state once the open fails. Auto advance skips it. An empty queue reports the matching sentinel
// errors.
func TestOpenErrors(t *testing.T) {
	t.Parallel()

	t.Run("manual play reports the error", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{})
		require.NoError(t, h.c.Play(t.Context(), items("gone"), 0), "play answers once the open starts")

		st := h.settle(t)
		require.ErrorIs(t, st.Err, errMissing)
		assert.Equal(t, StatusStopped, st.Status)
	})

	t.Run("auto advance skips it", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{"a": 100, "c": 100})
		require.NoError(t, h.c.Play(t.Context(), items("a", "gone", "c"), 0))

		st := h.play(t, 150)
		assert.Equal(t, "c", current(&st))
		require.ErrorIs(t, st.Err, errMissing)
	})

	t.Run("empty queue", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{})
		require.ErrorIs(t, h.c.Play(t.Context(), nil, 0), ErrNotFound)
		require.ErrorIs(t, h.c.Resume(t.Context()), queue.ErrNothingPlaying)
		require.ErrorIs(t, h.c.Prev(t.Context()), queue.ErrNothingPlaying)
	})
}

// TestDeviceErrorStops covers that a sink error stops playback and is reported in the state.
func TestDeviceErrorStops(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	require.NoError(t, h.c.Play(t.Context(), items("a"), 0))

	h.sink.SetErr(errDevice)

	st := h.settle(t)
	assert.Equal(t, StatusStopped, st.Status)
	require.ErrorIs(t, st.Err, errDevice)
}

// TestOpenSeekErrors covers that starting an entry rejects an unknown entry ID. It also covers that
// seeking a decoder that is not yet playing rejects a stream that is not seekable.
func TestOpenSeekErrors(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	ctrl := h.c

	err := ctrl.view(t.Context(), func(ctx context.Context) error {
		ctrl.queue.Replace(items("a"), 0)

		require.ErrorIs(t, ctrl.begin(ctx, 999, 0, StatusPlaying), ErrNotFound)
		assert.Nil(t, ctrl.loading, "nothing opens")

		return nil
	})
	require.NoError(t, err)

	dec := &decode.Decoded{
		Stream: &seqStream{opener: h.opener, frames: 10},
		Format: beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
		Frames: 10,
	}
	require.ErrorIs(t, seekDecoded(dec, 0), audio.ErrNotSeekable)
}

// TestUnknownLengthUsesMetadata covers a stream that reports no length, such as a remote MP3,
// taking its length from the queue item so the player can show the total and the bar.
func TestUnknownLengthUsesMetadata(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"remote": testRate * 4, "silent": testRate})
	h.opener.lengthless = map[string]bool{"remote": true, "silent": true}

	queued := items("remote", "silent")
	queued[0].Duration = 4 * time.Second

	require.NoError(t, h.c.Play(t.Context(), queued, 0))

	st := h.settle(t)
	assert.Equal(t, 4*time.Second, st.Duration, "the item's length fills in")

	require.NoError(t, h.c.Next(t.Context()))

	st = h.settle(t)
	assert.Equal(t, "silent", current(&st))
	assert.Zero(t, st.Duration, "no length anywhere stays unknown")
}

// liveOpener opens live streams whose first connection ends at once and which redial with
// redialer.
type liveOpener struct {
	*fakeOpener

	// redialer reopens the streams.
	redialer decode.Redialer
}

// waitingRedialer redials until ctx ends, so a stream stays reconnecting.
type waitingRedialer struct{}

// failingRedialer gives up at once.
type failingRedialer struct{}

// Open returns a live stream whose first connection holds no frames.
func (l *liveOpener) Open(ctx context.Context, _ *queue.Item) (*decode.Decoded, error) {
	l.mu.Lock()
	l.opened++
	l.mu.Unlock()

	feed := decode.Feed{
		Decoded: &decode.Decoded{
			Stream: &seqStream{opener: l.fakeOpener, frames: 0},
			Format: beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
		},
		Stop: nil,
	}

	return decode.NewLive(ctx, feed, l.redialer), nil
}

// Redial gives up.
func (failingRedialer) Redial(context.Context) (decode.Feed, error) {
	return decode.Feed{}, errMissing
}

// Redial waits until ctx ends.
func (waitingRedialer) Redial(ctx context.Context) (decode.Feed, error) {
	<-ctx.Done()

	return decode.Feed{}, ctx.Err()
}

// TestReconnectingState covers a live stream whose connection ended: the state reports it as
// reconnecting while it redials.
func TestReconnectingState(t *testing.T) {
	t.Parallel()

	live := &liveOpener{fakeOpener: &fakeOpener{}, redialer: waitingRedialer{}}
	h := newHarnessFor(t, live, live.fakeOpener)

	require.NoError(t, h.c.Play(t.Context(), items("station"), 0))

	st := h.waitState(t, func(st *State) bool { return st.Reconnecting })
	assert.Equal(t, StatusPlaying, st.Status)
}

// TestLiveGiveUpStops covers a live stream whose redials give up. The stream ends with the
// redial's error, which the state reports. Playback stops, as for a track that fails.
func TestLiveGiveUpStops(t *testing.T) {
	t.Parallel()

	live := &liveOpener{fakeOpener: &fakeOpener{}, redialer: failingRedialer{}}
	h := newHarnessFor(t, live, live.fakeOpener)

	require.NoError(t, h.c.Play(t.Context(), items("station"), 0))

	// The stream ends on the audio thread, so the device plays until it does.
	var st State

	for deadline := time.Now().Add(eventually); ; time.Sleep(time.Millisecond) {
		st = h.play(t, 10)
		if st.Status == StatusStopped {
			break
		}

		require.True(t, time.Now().Before(deadline), "playback never stopped")
	}

	require.ErrorIs(t, st.Err, errMissing)
	assert.False(t, st.Reconnecting)
}

// TestCollectClosesOffTheLoop covers a finished track whose decoder takes long to close, as an
// ffmpeg decoder waits for its process. The controller answers at once meanwhile. The decoder
// closes once it can.
func TestCollectClosesOffTheLoop(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 100, "b": 1000})
	stuck, closing := make(chan struct{}), make(chan string, 1)

	var unstick sync.Once

	t.Cleanup(func() { unstick.Do(func() { close(stuck) }) })

	h.opener.mu.Lock()
	h.opener.stuck, h.opener.closing = map[string]chan struct{}{"a": stuck}, closing
	h.opener.mu.Unlock()

	require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
	h.await(t, func(st *State) bool { return st.Heard() })
	h.sink.Advance(300)
	assert.Equal(t, "a", <-closing, "the finished track's decoder starts closing")

	ctx, cancel := context.WithTimeout(t.Context(), atOnce)
	defer cancel()

	require.NoError(t, h.c.SetVolume(ctx, 1), "the controller answers while a decoder closes")

	unstick.Do(func() { close(stuck) })

	require.Eventually(t, func() bool {
		_, closed := h.opener.counts()

		return closed >= 1
	}, time.Second, time.Millisecond, "the finished track's decoder closes")
}
