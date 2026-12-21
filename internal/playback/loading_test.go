// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// TestSlowOpenAnswers covers a source that takes long to open the entry to play.
//
// Every command answers at once while it opens. The snapshot shows the entry as current and
// loading, with its queue item's length and the gain it plays at. A pause made meanwhile opens the
// entry paused.
func TestSlowOpenAnswers(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 5000})
	starts := holdOpens(h.opener, "a")

	queued := items("a")
	queued[0].Duration = 3 * time.Second
	queued[0].Gain = dbGain(-6, -3)
	trackGain := replaygain.Applied{DB: -6, Peak: 0, Source: replaygain.SourceTrack, Limited: false}

	require.NoError(t, h.c.SetReplayGain(t.Context(), replaygain.Settings{Mode: replaygain.ModeTrack, Preamp: 0, Fallback: 0, Clip: false}))
	require.NoError(t, h.c.Play(t.Context(), queued, 0), "play answers once the open starts")
	assert.Equal(t, "a", <-starts)

	ctx, cancel := context.WithTimeout(t.Context(), atOnce)
	defer cancel()

	st, err := h.c.State(ctx)
	require.NoError(t, err)
	assert.True(t, st.Loading)
	assert.Equal(t, "a", current(&st), "the opening entry is current")
	assert.Equal(t, StatusPlaying, st.Status, "the status is what the entry does once it opens")
	assert.False(t, st.Heard())
	assert.Zero(t, st.Position)
	assert.Equal(t, 3*time.Second, st.Duration, "the queue item's length shows")
	assert.Equal(t, trackGain, st.Gain, "the gain the entry plays at shows")

	albumGain := replaygain.Applied{DB: -3, Peak: 0, Source: replaygain.SourceAlbum, Limited: false}
	require.NoError(t, h.c.SetReplayGain(ctx, replaygain.Settings{Mode: replaygain.ModeAlbum, Preamp: 0, Fallback: 0, Clip: false}))

	st, err = h.c.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, albumGain, st.Gain, "the gain follows a settings change while the entry opens")

	require.NoError(t, h.c.SetVolume(ctx, 0.5))

	states, err := h.c.Subscribe(ctx)
	require.NoError(t, err)

	got := <-states
	assert.True(t, got.Loading)
	assert.InDelta(t, 0.5, got.Volume, 0)

	require.NoError(t, h.c.Pause(ctx))

	st, err = h.c.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, StatusPaused, st.Status)
	assert.True(t, st.Loading)

	release(h.opener, "a")

	st = h.settle(t)
	assert.False(t, st.Loading)
	assert.Equal(t, StatusPaused, st.Status, "a pause made while the entry opened opens it paused")
	assert.Equal(t, 5*time.Second, st.Duration, "the decoder's length replaces the item's")
	assert.Equal(t, albumGain, st.Gain, "the track plays at the gain it showed")
	assert.False(t, h.sink.Playing())

	require.NoError(t, h.c.Resume(t.Context()))
	assert.True(t, new(h.settle(t)).Heard())
	assert.True(t, h.sink.Playing())
}

// TestSeekWhileOpening covers a seek made while the entry to play opens. It answers at once and the
// position shows its target. The entry starts there once it opens, in place for a local track and
// by reopening for a remote one.
func TestSeekWhileOpening(t *testing.T) {
	t.Parallel()

	t.Run("local", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{"a": 5000})
		starts := holdOpens(h.opener, "a")

		require.NoError(t, h.c.Play(t.Context(), items("a"), 0))
		<-starts

		ctx, cancel := context.WithTimeout(t.Context(), atOnce)
		defer cancel()

		require.NoError(t, h.c.Seek(ctx, 2*time.Second))

		st, err := h.c.State(ctx)
		require.NoError(t, err)
		assert.True(t, st.Loading)
		assert.Equal(t, 2*time.Second, st.Position, "the position shows the seek's target")

		release(h.opener, "a")

		st = h.settle(t)
		assert.Equal(t, 2*time.Second, st.Position)
		assert.Equal(t, uint64(1), st.Seeks, "the seek counts once, though the entry opened at its start")

		out := h.sink.Advance(1)
		require.Len(t, out, 1)
		assert.InDelta(t, 2000, out[0][0], 0, "the track starts at the target")
	})

	t.Run("remote", func(t *testing.T) {
		t.Parallel()

		remote := newRemote(map[string]int{"a": 5000})
		h := newHarnessFor(t, remote, remote.fakeOpener)
		starts := holdOpens(remote.fakeOpener, "a")

		require.NoError(t, h.c.Play(t.Context(), items("a"), 0))
		<-starts

		require.NoError(t, h.c.Seek(t.Context(), 3*time.Second))
		release(remote.fakeOpener, "a")

		assert.Equal(t, 3*time.Second, <-remote.started, "the opened track reopens at the target")

		st := h.waitState(t, func(st *State) bool { return !st.Loading })
		assert.Equal(t, 3*time.Second, st.Position, "the position shows the target while the track reopens")

		// The state shows the target at once, so wait for the reopened track to be swapped in.
		require.Eventually(t, func() bool {
			swapped := false

			err := h.c.view(t.Context(), func(context.Context) error {
				swapped = h.c.jobs.Reopening() == nil

				return nil
			})

			return err == nil && swapped
		}, eventually, time.Millisecond)

		out := h.sink.Advance(1)
		require.Len(t, out, 1)
		assert.InDelta(t, 3000, out[0][0], 0)
	})
}

// TestSkipForwardWhileOpening covers entries that fail to open one after another.
//
// Each takes long to answer, and shows as current and loading while it opens, with the failures
// before it in the state. The entry that opens plays with every failure in the state, the chosen
// entry's first.
func TestSkipForwardWhileOpening(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"b": 1000})
	starts := holdOpens(h.opener, "gone1", "gone2")

	require.NoError(t, h.c.Play(t.Context(), items("gone1", "gone2", "b"), 0))
	assert.Equal(t, "gone1", <-starts)

	st := h.await(t, func(st *State) bool { return st.Loading })
	assert.Equal(t, "gone1", current(&st))
	require.NoError(t, st.Err)

	release(h.opener, "gone1")
	assert.Equal(t, "gone2", <-starts)

	st = h.await(t, func(st *State) bool { return current(st) == "gone2" })
	assert.True(t, st.Loading)
	assert.Equal(t, StatusPlaying, st.Status)

	var failure *queue.PlayError
	require.ErrorAs(t, st.Err, &failure, "the failure shows while the next entry opens")
	assert.Equal(t, "gone1", failure.Title)

	release(h.opener, "gone2")

	st = h.settle(t)
	assert.Equal(t, "b", current(&st))
	assert.True(t, st.Heard())
	require.ErrorAs(t, st.Err, &failure)
	assert.Equal(t, "gone1", failure.Title, "the chosen entry's failure comes first")
	assert.Len(t, joinedErrors(st.Err), 2, "both failures show")
}

// TestPromotedOpenClosesLate covers an open that a command abandons after it became the current
// entry's, once the track before it was heard to its end. The decoder it brings late is closed, and
// what the command chose plays.
func TestPromotedOpenClosesLate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// act is the command that abandons the open.
		act func(ctx context.Context, h *harness) error
		// name names the case.
		name string
		// want is the ref current once the command is done.
		want string
		// status is the status once the command is done.
		status Status
	}{
		{
			name:   "stop",
			act:    func(ctx context.Context, h *harness) error { return h.c.Stop(ctx) },
			want:   "b",
			status: StatusStopped,
		},
		{
			name:   "next",
			act:    func(ctx context.Context, h *harness) error { return h.c.Next(ctx) },
			want:   "c",
			status: StatusPlaying,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, map[string]int{"a": 100, "b": 1000, "c": 1000})
			starts := holdOpens(h.opener, "b")

			require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c"), 0))
			assert.Equal(t, "a", <-starts)
			assert.Equal(t, "b", <-starts)

			h.await(t, func(st *State) bool { return st.Heard() })

			for range 6 {
				h.sink.Advance(testAhead / 2)
			}

			h.await(t, func(st *State) bool { return current(st) == "b" && st.Loading })
			require.NoError(t, tt.act(t.Context(), h))

			release(h.opener, "b")

			require.Eventually(t, func() bool { return h.opener.lateOpens() == 1 }, eventually, time.Millisecond,
				"the promoted open is abandoned")

			st := h.settle(t)
			assert.Equal(t, tt.want, current(&st))
			assert.Equal(t, tt.status, st.Status)
			assert.False(t, st.Loading)

			loaded := h.loadedTracks(t)

			require.Eventually(t, func() bool {
				opened, closed := h.opener.counts()

				return opened-closed == loaded
			}, eventually, time.Millisecond, "the decoder that came late is closed")
		})
	}
}

// joinedErrors returns the errors err joins, or err alone when it joins none.
//
// Parameters:
//   - err: the error.
//
// Returns:
//   - []error: the errors.
func joinedErrors(err error) []error {
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		return many.Unwrap()
	}

	return []error{err}
}
