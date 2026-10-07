// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// TestPlayAdvancesThroughQueue covers that Play starts the chosen entry and that playback moves
// through the queue, stopping the device when the queue ends.
func TestPlayAdvancesThroughQueue(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 100, "b": 100, "c": 100})
	require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c"), 0))

	st := h.settle(t)
	assert.Equal(t, StatusPlaying, st.Status)
	assert.Equal(t, "a", current(&st))
	assert.Equal(t, 100*time.Millisecond, st.Duration)
	assert.True(t, h.sink.Playing())

	st = h.play(t, 150)
	assert.Equal(t, "b", current(&st))
	assert.Equal(t, 50*time.Millisecond, st.Position)

	st = h.play(t, 200)
	assert.Equal(t, StatusStopped, st.Status, "the queue ended")
	assert.Empty(t, current(&st))
	assert.False(t, h.sink.Playing())
}

// TestNextAndPrev covers Next and Prev: Prev restarts a track past the restart threshold and
// goes back otherwise, Prev on the first entry restarts it, and Next on the last entry stops.
func TestNextAndPrev(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 10000, "b": 10000, "c": 10000})
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 0))

	require.NoError(t, h.c.Next(ctx))
	assert.Equal(t, "b", current(new(h.settle(t))))

	st := h.play(t, 4000)
	require.Equal(t, 4*time.Second, st.Position)

	require.NoError(t, h.c.Prev(ctx))

	st = h.settle(t)
	assert.Equal(t, "b", current(&st), "prev restarts a track past the threshold")
	assert.Zero(t, st.Position)

	require.NoError(t, h.c.Prev(ctx))
	assert.Equal(t, "a", current(new(h.settle(t))))

	require.NoError(t, h.c.Prev(ctx))
	assert.Equal(t, "a", current(new(h.settle(t))), "prev on the first entry restarts it")

	require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 2))
	require.NoError(t, h.c.Next(ctx))
	assert.Equal(t, StatusStopped, h.settle(t).Status, "next on the last entry stops")
}

// TestRepeat covers RepeatOne and RepeatAll on auto advance, and that turning repeat off drops
// a wrap that is already queued.
func TestRepeat(t *testing.T) {
	t.Parallel()

	t.Run("one repeats until skipped", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100, "b": 100})
		require.NoError(t, h.c.SetRepeat(ctx, RepeatOne))
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))

		st := h.play(t, 250)
		assert.Equal(t, "a", current(&st))
		assert.Equal(t, 50*time.Millisecond, st.Position)
		assert.Equal(t, RepeatOne, st.Repeat)

		require.NoError(t, h.c.Next(ctx))
		assert.Equal(t, "b", current(new(h.settle(t))))
	})

	t.Run("all wraps around", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100, "b": 100})
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))
		require.NoError(t, h.c.SetRepeat(ctx, RepeatAll))

		st := h.play(t, 250)
		assert.Equal(t, "a", current(&st))
		assert.Equal(t, StatusPlaying, st.Status)
	})

	t.Run("turning repeat off drops the queued wrap", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100})
		require.NoError(t, h.c.SetRepeat(ctx, RepeatOne))
		require.NoError(t, h.c.Play(ctx, items("a"), 0))
		require.NoError(t, h.c.SetRepeat(ctx, RepeatOff))

		assert.Equal(t, StatusStopped, h.play(t, 200).Status)
	})
}

// TestShuffle covers that shuffling plays the chosen entry first and keeps every entry, and that
// turning shuffle off restores the added order without changing the current entry.
func TestShuffle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	frames := map[string]int{"a": 1000, "b": 1000, "c": 1000, "d": 1000, "e": 1000}
	h := newHarness(t, frames)

	require.NoError(t, h.c.SetShuffle(ctx, true))
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c", "d", "e"), 2))

	st := h.settle(t)
	assert.True(t, st.Shuffle)
	assert.Equal(t, "c", current(&st))
	assert.Equal(t, 0, st.Index(), "the chosen entry plays first")
	assert.ElementsMatch(t, []string{"a", "b", "c", "d", "e"}, refs(&st))

	require.NoError(t, h.c.SetShuffle(ctx, false))

	st = h.settle(t)
	assert.Equal(t, []string{"a", "b", "c", "d", "e"}, refs(&st))
	assert.Equal(t, "c", current(&st))
}

// TestRemove covers removing the queued next entry, an entry before the current one, the current
// entry, and an unknown ID.
func TestRemove(t *testing.T) {
	t.Parallel()

	t.Run("queued next", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 1000, "b": 1000, "c": 1000})
		require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 0))

		st := h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Queue[1].ID))

		st = h.play(t, 1100)
		assert.Equal(t, []string{"a", "c"}, refs(&st))
		assert.Equal(t, "c", current(&st))
	})

	t.Run("before current", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 1000, "b": 1000, "c": 1000})
		require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 1))

		st := h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Queue[0].ID))

		st = h.play(t, 100)
		assert.Equal(t, "b", current(&st))
		assert.Equal(t, 0, st.Index())
		assert.Equal(t, 100*time.Millisecond, st.Position, "playback is not interrupted")
	})

	t.Run("current", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 1000, "b": 1000})
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))

		st := h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Current))
		assert.Equal(t, "b", current(new(h.settle(t))))

		st = h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Current))

		st = h.settle(t)
		assert.Equal(t, StatusStopped, st.Status)
		assert.Empty(t, st.Queue)
	})

	t.Run("unknown", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{"a": 1000})
		require.NoError(t, h.c.Play(t.Context(), items("a"), 0))
		require.ErrorIs(t, h.c.Remove(t.Context(), 999), ErrNotFound)
	})
}

// TestJump covers that Jump plays the chosen entry without changing the queue and rejects an
// unknown ID.
func TestJump(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000, "b": 1000, "c": 1000})
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 0))

	st := h.settle(t)
	require.NoError(t, h.c.Jump(ctx, st.Queue[2].ID))

	st = h.settle(t)
	assert.Equal(t, "c", current(&st))
	assert.Equal(t, []string{"a", "b", "c"}, refs(&st), "jumping keeps the queue")
	require.ErrorIs(t, h.c.Jump(ctx, 999), ErrNotFound)
}

// TestSeek covers that Seek needs a current track, moves the position while playing, and keeps a
// paused track paused.
func TestSeek(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 10000})

	require.ErrorIs(t, h.c.Seek(ctx, time.Second), ErrNothingPlaying)

	require.NoError(t, h.c.Play(ctx, items("a"), 0))
	h.play(t, 100)

	require.NoError(t, h.c.Seek(ctx, 5*time.Second))
	assert.Equal(t, 5*time.Second, h.settle(t).Position)
	assert.Equal(t, 5100*time.Millisecond, h.play(t, 100).Position)

	require.NoError(t, h.c.Pause(ctx))
	require.NoError(t, h.c.Seek(ctx, 2*time.Second))

	st := h.settle(t)
	assert.Equal(t, 2*time.Second, st.Position)
	assert.Equal(t, StatusPaused, st.Status, "seeking keeps a paused track paused")
	assert.False(t, h.sink.Playing())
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

// TestOpenErrors covers how a track that fails to open is handled: a manual play reports it, auto
// advance skips it, and an empty queue reports the matching sentinel errors.
func TestOpenErrors(t *testing.T) {
	t.Parallel()

	t.Run("manual play reports the error", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{})
		err := h.c.Play(t.Context(), items("gone"), 0)
		require.ErrorIs(t, err, errMissing)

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
		require.ErrorIs(t, h.c.Resume(t.Context()), ErrNothingPlaying)
		require.ErrorIs(t, h.c.Prev(t.Context()), ErrNothingPlaying)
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

// TestTransportAndVolume covers Add, Resume, Toggle, Pause, Stop and SetVolume, including that
// Stop keeps the current entry and that the volume is clamped to [0, 1].
func TestTransportAndVolume(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000, "b": 1000})
	require.NoError(t, h.c.Add(ctx, items("a", "b")))
	require.NoError(t, h.c.Resume(ctx), "resume when stopped starts the queue")
	assert.Equal(t, "a", current(new(h.settle(t))))

	require.NoError(t, h.c.Toggle(ctx))
	assert.Equal(t, StatusPaused, h.settle(t).Status)
	assert.False(t, h.sink.Playing())

	require.NoError(t, h.c.Pause(ctx))
	require.NoError(t, h.c.Toggle(ctx))
	assert.Equal(t, StatusPlaying, h.settle(t).Status)
	require.NoError(t, h.c.Resume(ctx))

	require.NoError(t, h.c.Stop(ctx))

	st := h.settle(t)
	assert.Equal(t, StatusStopped, st.Status)
	assert.Equal(t, "a", current(&st), "stop keeps the current entry")

	require.NoError(t, h.c.Resume(ctx))
	assert.Equal(t, "a", current(new(h.settle(t))))

	require.NoError(t, h.c.SetVolume(ctx, 1.5))
	assert.InDelta(t, 1.0, h.sink.Volume(), 0)
	require.NoError(t, h.c.SetVolume(ctx, -1))
	assert.InDelta(t, 0.0, h.settle(t).Volume, 0)
	require.NoError(t, h.c.SetVolume(ctx, 0.4))
	assert.InDelta(t, 0.4, h.sink.Volume(), 0)
}

// TestOpenSeekErrors covers that open rejects an unknown entry ID and that seekDecoded rejects a
// stream that is not seekable.
func TestOpenSeekErrors(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	ctrl := h.c

	err := ctrl.view(t.Context(), func(ctx context.Context) error {
		ctrl.queue.replace(items("a"), 0)

		_, openErr := ctrl.open(ctx, 999, 0)
		require.ErrorIs(t, openErr, ErrNotFound)

		return nil
	})
	require.NoError(t, err)

	dec := &audio.Decoded{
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

// TestStreamTitle covers a live stream's title showing while its entry is current, a title for
// another stream being kept until that stream plays, and the title going with its entry.
func TestStreamTitle(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"station": testRate * 4, "next": testRate * 4})
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("station", "next"), 0))
	require.NoError(t, h.c.SetStreamTitle(ctx, "test", "station", "Massive Attack - Teardrop"))

	st := h.settle(t)
	assert.Equal(t, "Massive Attack - Teardrop", st.StreamTitle)

	require.NoError(t, h.c.SetStreamTitle(ctx, "test", "next", "Up next"))

	st = h.settle(t)
	assert.Empty(t, st.StreamTitle, "another stream's title waits for its entry")

	require.NoError(t, h.c.Next(ctx))

	st = h.settle(t)
	assert.Equal(t, "Up next", st.StreamTitle)
}
