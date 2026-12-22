// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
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

// TestNextAndPrev covers Next and Prev. Prev restarts a track more than 3 seconds in and the first
// entry, and goes back otherwise. Next on the last entry stops.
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

// TestRepeat covers RepeatOne and RepeatAll on auto advance, and that turning repeat off drops a
// wrap that is already queued.
func TestRepeat(t *testing.T) {
	t.Parallel()

	t.Run("one repeats until skipped", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100, "b": 100})
		require.NoError(t, h.c.SetRepeat(ctx, queue.RepeatOne))
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))

		st := h.play(t, 250)
		assert.Equal(t, "a", current(&st))
		assert.Equal(t, 50*time.Millisecond, st.Position)
		assert.Equal(t, queue.RepeatOne, st.Repeat)

		require.NoError(t, h.c.Next(ctx))
		assert.Equal(t, "b", current(new(h.settle(t))))
	})

	t.Run("all wraps around", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100, "b": 100})
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))
		require.NoError(t, h.c.SetRepeat(ctx, queue.RepeatAll))

		st := h.play(t, 250)
		assert.Equal(t, "a", current(&st))
		assert.Equal(t, StatusPlaying, st.Status)
	})

	t.Run("turning repeat off drops the queued wrap", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100})
		require.NoError(t, h.c.SetRepeat(ctx, queue.RepeatOne))
		require.NoError(t, h.c.Play(ctx, items("a"), 0))
		require.NoError(t, h.c.SetRepeat(ctx, queue.RepeatOff))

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

	require.ErrorIs(t, h.c.Seek(ctx, time.Second), queue.ErrNothingPlaying)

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

// TestTransportAndVolume covers Add, Resume, Toggle, Pause, Stop, and SetVolume. Stop leaves the
// current entry current. The volume is clamped to [0, 1], infinities included, and NaN leaves it as
// it is.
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
	assert.InDelta(t, 0.064, h.sink.Volume(), 1e-12, "the output plays at the cube of the volume")
	require.NoError(t, h.c.SetVolume(ctx, math.NaN()))
	assert.InDelta(t, 0.4, h.settle(t).Volume, 0)
	assert.InDelta(t, 0.064, h.sink.Volume(), 1e-12)
	require.NoError(t, h.c.SetVolume(ctx, math.Inf(1)))
	assert.InDelta(t, 1.0, h.sink.Volume(), 0)
	require.NoError(t, h.c.SetVolume(ctx, math.Inf(-1)))
	assert.InDelta(t, 0.0, h.sink.Volume(), 0)
}

// TestMute covers SetMuted. Muting sets the output's gain to 0 and leaves the volume as the level
// to return to, and unmuting brings that level back. A volume change ends the mute at the new
// level. Restoring a saved queue leaves the output unmuted.
func TestMute(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000})
	require.NoError(t, h.c.SetVolume(ctx, 0.72))

	require.NoError(t, h.c.SetMuted(ctx, true))

	st := h.settle(t)
	assert.True(t, st.Muted)
	assert.InDelta(t, 0.72, st.Volume, 0, "the volume is the level to return to")
	assert.InDelta(t, 0.0, st.OutputVolume(), 0)
	assert.InDelta(t, 0.0, h.sink.Volume(), 0, "the output is silent")

	require.NoError(t, h.c.SetMuted(ctx, false))

	st = h.settle(t)
	assert.False(t, st.Muted)
	assert.InDelta(t, 0.373248, h.sink.Volume(), 1e-12, "unmuting brings the level back")

	require.NoError(t, h.c.SetMuted(ctx, true))
	require.NoError(t, h.c.SetVolume(ctx, 0.5))

	st = h.settle(t)
	assert.False(t, st.Muted, "a volume change ends the mute")
	assert.InDelta(t, 0.125, h.sink.Volume(), 1e-12)

	require.NoError(t, h.c.SetMuted(ctx, true))
	require.NoError(t, h.c.Restore(ctx, &queue.Saved{Items: items("a"), Current: 0, Volume: 0.3}))

	st = h.settle(t)
	assert.False(t, st.Muted, "a restored queue plays unmuted")
	assert.InDelta(t, 0.027, h.sink.Volume(), 1e-12)
}

// TestRestoreLength covers the length shown before playback starts. It is the current entry's, and 0
// for a queue without a current entry or once the entry is removed.
func TestRestoreLength(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, uniform(1000, "a"))

	saved := &queue.Saved{Items: items("a"), Order: []int{0}, Current: 0, Position: time.Second, Volume: 1}
	saved.Items[0].Duration = time.Minute
	require.NoError(t, h.c.Restore(ctx, saved))

	st := h.settle(t)
	assert.Equal(t, StatusStopped, st.Status)
	assert.Equal(t, time.Second, st.Position)
	assert.Equal(t, time.Minute, st.Duration)

	require.NoError(t, h.c.RemoveEntries(ctx, []uint64{st.Current}))
	assert.Zero(t, h.settle(t).Duration, "a removed entry leaves no length")

	require.NoError(t, h.c.Restore(ctx, saved))

	saved.Current = -1
	require.NoError(t, h.c.Restore(ctx, saved))
	assert.Zero(t, h.settle(t).Duration, "no entry is current")
}

// TestRestoredQueueKeepsItsOffset covers resuming a restored queue. A saved position is where the
// entry starts, whatever its item says. A queue saved at the entry's start starts the entry where
// its item resumes.
func TestRestoredQueueKeepsItsOffset(t *testing.T) {
	t.Parallel()

	// tests lists the saved position and where the entry starts.
	tests := []struct {
		name  string
		saved time.Duration
		want  time.Duration
		asks  int
	}{
		{name: "partway", saved: 3 * time.Second, want: 3 * time.Second, asks: 0},
		{name: "at its start", saved: 0, want: 2 * time.Second, asks: 1},
	}

	for _, kind := range resumingKinds() {
		for _, tt := range tests {
			t.Run(kind.name+" "+tt.name, func(t *testing.T) {
				t.Parallel()

				h, resumer := newResuming(t, kind, map[string]int{"b": 5000})

				saved := &queue.Saved{Items: items("b"), Order: []int{0}, Current: 0, Position: tt.saved, Volume: 1}
				require.NoError(t, h.c.Restore(t.Context(), saved))
				require.NoError(t, h.c.Resume(t.Context()))

				assertStartsAt(t, h, "b", tt.want)
				assert.Equal(t, tt.asks, resumer.lookups("b"))
			})
		}
	}
}

// TestRestoreVolume covers a saved volume out of range or not a number, which Restore clamps, with
// NaN read as full volume rather than reaching the output.
func TestRestoreVolume(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// saved is the saved volume.
		saved float64
		// want is the volume restored.
		want float64
		// gain is the gain the output plays at.
		gain float64
	}{
		{name: "in range", saved: 0.3, want: 0.3, gain: 0.027},
		{name: "too loud", saved: 2, want: 1, gain: 1},
		{name: "not a number", saved: math.NaN(), want: 1, gain: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, map[string]int{"a": 1000})
			saved := &queue.Saved{Items: items("a"), Order: []int{0}, Current: 0, Position: 0, Volume: tt.saved}

			require.NoError(t, h.c.Restore(t.Context(), saved))
			assert.InDelta(t, tt.want, h.settle(t).Volume, 0)
			assert.InDelta(t, tt.gain, h.sink.Volume(), 1e-12)
		})
	}
}

// TestSleepAtTime covers a sleep timer set for a time. Playback plays on until the time comes,
// then pauses, and the timer turns off. A timer that runs out while paused turns off and leaves
// playback as it is.
func TestSleepAtTime(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 100000})
	require.NoError(t, h.c.Play(ctx, items("a"), 0))
	require.NoError(t, h.c.SetSleep(ctx, sleep.In(time.Now(), time.Hour)))

	st := h.tick(t)
	assert.Equal(t, StatusPlaying, st.Status, "the time has not come")
	assert.True(t, st.Sleep.On())

	require.NoError(t, h.c.SetSleep(ctx, sleep.In(time.Now(), -time.Second)))

	st = h.tick(t)
	assert.Equal(t, StatusPaused, st.Status, "the time has come")
	assert.False(t, st.Sleep.On(), "the timer turns off")
	assert.False(t, h.sink.Playing())

	require.NoError(t, h.c.SetSleep(ctx, sleep.In(time.Now(), -time.Second)))

	st = h.tick(t)
	assert.Equal(t, StatusPaused, st.Status)
	assert.False(t, st.Sleep.On(), "a timer that runs out while paused turns off")
}
