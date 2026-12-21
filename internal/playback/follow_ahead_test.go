// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestSlowNextKeepsPlaying covers the entry to follow the current one taking long to open for
// gapless playback. The current track plays on and the controller answers meanwhile. Once the
// entry opens, it follows the current track on the exact frame.
func TestSlowNextKeepsPlaying(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000, "b": 1000})
	starts := holdOpens(h.opener, "b")

	require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
	assert.Equal(t, "a", <-starts)
	assert.Equal(t, "b", <-starts, "the next entry opens ahead")

	h.await(t, func(st *State) bool { return st.Heard() })

	for range 8 {
		require.Len(t, h.sink.Advance(testAhead/2), testAhead/2, "the current track plays on")
	}

	ctx, cancel := context.WithTimeout(t.Context(), atOnce)
	defer cancel()

	require.NoError(t, h.c.SetVolume(ctx, 1))

	st := h.await(t, func(st *State) bool { return st.Position == 200*time.Millisecond })
	assert.Equal(t, "a", current(&st))
	assert.False(t, st.Loading, "the current entry is not the one opening")

	release(h.opener, "b")
	assert.Equal(t, st.Queue[1].ID, h.queuedNext(t), "the entry that opened is queued")

	out := h.sink.Advance(850)
	require.Len(t, out, 850)
	assert.InDelta(t, 999, out[799][0], 0, "a plays to its last frame")
	assert.InDelta(t, 0, out[800][0], 0, "b follows on the next frame")
	assert.Equal(t, "b", current(new(h.settle(t))))
}

// TestSlowNextBecomesLoading covers the current track ending while the entry to follow it still
// opens. Once the track has been heard to its end, that entry is current and loading, and it plays
// from its start once it opens.
func TestSlowNextBecomesLoading(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 100, "b": 1000})
	starts := holdOpens(h.opener, "b")

	queued := items("a", "b")
	queued[1].Duration = 4 * time.Second

	require.NoError(t, h.c.Play(t.Context(), queued, 0))
	assert.Equal(t, "a", <-starts)
	assert.Equal(t, "b", <-starts)

	h.await(t, func(st *State) bool { return st.Heard() })

	for range 6 {
		h.sink.Advance(testAhead / 2)
	}

	st := h.await(t, func(st *State) bool { return current(st) == "b" })
	assert.True(t, st.Loading)
	assert.Equal(t, StatusPlaying, st.Status)
	assert.Zero(t, st.Position)
	assert.Equal(t, 4*time.Second, st.Duration, "the queue item's length shows")
	require.NoError(t, st.Err)

	release(h.opener, "b")

	st = h.settle(t)
	assert.Equal(t, "b", current(&st))
	assert.True(t, st.Heard())

	out := h.sink.Advance(1)
	require.Len(t, out, 1)
	assert.InDelta(t, 0, out[0][0], 0, "b plays from its start")
}

// TestSlowNextFails covers the entry to follow the current one failing to open after the current
// track ended, after which playback moves on to the entry after it, with the failure in the state.
func TestSlowNextFails(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 100, "c": 1000})
	starts := holdOpens(h.opener, "gone")

	require.NoError(t, h.c.Play(t.Context(), items("a", "gone", "c"), 0))
	assert.Equal(t, "a", <-starts)
	assert.Equal(t, "gone", <-starts)

	h.await(t, func(st *State) bool { return st.Heard() })

	for range 6 {
		h.sink.Advance(testAhead / 2)
	}

	h.await(t, func(st *State) bool { return current(st) == "gone" && st.Loading })
	release(h.opener, "gone")

	st := h.settle(t)
	assert.Equal(t, "c", current(&st))
	assert.True(t, st.Heard())
	require.ErrorIs(t, st.Err, errMissing)

	var failure *queue.PlayError
	require.ErrorAs(t, st.Err, &failure)
	assert.Equal(t, "gone", failure.Title)
}

// TestGaplessNextResumes covers playing on into an entry whose item resumes.
//
// The open ahead of it for gapless playback starts it where it resumes. It follows the current
// track on the next frame, and the position counts from there. Both hold when it opened in time and
// when the current track ended while it still opened.
func TestGaplessNextResumes(t *testing.T) {
	t.Parallel()

	for _, kind := range resumingKinds() {
		t.Run(kind.name+" opened in time", func(t *testing.T) {
			t.Parallel()

			h, resumer := newResuming(t, kind, map[string]int{"a": 100, "b": 5000})
			require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))

			st := h.settle(t)
			assert.Equal(t, st.Queue[1].ID, h.queuedNext(t), "b opened ahead")
			assert.Equal(t, 1, resumer.lookups("b"))

			out := h.sink.Advance(150)
			require.Len(t, out, 150)
			assert.InDelta(t, 99, out[99][0], 0, "a plays to its last frame")
			assert.InDelta(t, 2000, out[100][0], 0, "b follows on the next frame where it resumes")

			st = h.settle(t)
			assert.Equal(t, "b", current(&st))
			assert.Equal(t, 2050*time.Millisecond, st.Position, "the position counts from where b resumed")
		})

		t.Run(kind.name+" still opening", func(t *testing.T) {
			t.Parallel()

			opener, fake := kind.open(map[string]int{"a": 100, "b": 5000})
			resumer := &fakeResumer{at: map[string]time.Duration{"b": 2 * time.Second}}
			h := newHarnessWith(t, opener, fake, resumer)
			starts := holdOpens(fake, "b")

			require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
			assert.Equal(t, "a", <-starts)
			assert.Equal(t, "b", <-starts)

			h.await(t, func(st *State) bool { return st.Heard() })

			for range 6 {
				h.sink.Advance(testAhead / 2)
			}

			st := h.await(t, func(st *State) bool { return current(st) == "b" })
			assert.True(t, st.Loading)

			release(fake, "b")

			assertStartsAt(t, h, "b", 2*time.Second)
		})
	}
}

// TestLiveEntryOpensAfterTrackDecodes covers a live stream that follows a track, which connects
// only once the track has decoded. A stream connected earlier would buffer audio that goes stale
// while the track plays. The stream then plays after the track's last frames.
func TestLiveEntryOpensAfterTrackDecodes(t *testing.T) {
	t.Parallel()

	h := stationHarness(t)

	require.NoError(t, h.c.Play(t.Context(), items("song", "station"), 0))

	st := h.play(t, testRate/2)
	assert.Equal(t, "song", current(&st))
	assert.Zero(t, h.opener.tries("station"), "the stream waits while the track decodes")
	assert.Zero(t, h.queuedNext(t))

	st = h.play(t, testRate/2+testAhead)
	assert.Equal(t, "station", current(&st))
	assert.Equal(t, StatusPlaying, st.Status)
	assert.Equal(t, 1, h.opener.tries("station"))
}

// TestLiveEntryFailsToOpenAfterTrack covers a live stream that follows a track and fails to open.
// Playback ends with its failure after the track, as it does for any entry that follows.
func TestLiveEntryFailsToOpenAfterTrack(t *testing.T) {
	t.Parallel()

	opener := &fakeOpener{
		frames: map[string]int{"song": testRate},
		feeds:  map[string]*audio.LiveFeed{"gone": new(audio.LiveFeed)},
	}
	h := newHarnessFor(t, opener, opener)

	require.NoError(t, h.c.Play(t.Context(), items("song", "gone"), 0))

	st := h.play(t, testRate+testAhead)
	assert.Equal(t, StatusStopped, st.Status)
	require.ErrorIs(t, st.Err, errMissing)
}

// TestLiveEntryDoesNotFollowItself covers a repeating queue whose one entry is a live stream. The
// stream never ends by itself, and the controller does not open a second connection in case it
// does.
func TestLiveEntryDoesNotFollowItself(t *testing.T) {
	t.Parallel()

	for _, mode := range []queue.Repeat{queue.RepeatAll, queue.RepeatOne} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()

			h := stationHarness(t)
			ctx := t.Context()

			require.NoError(t, h.c.Play(ctx, items("station"), 0))
			require.NoError(t, h.c.SetRepeat(ctx, mode))

			h.settle(t)
			assert.Zero(t, h.queuedNext(t))
			assert.Equal(t, 1, h.opener.tries("station"))
		})
	}
}

// TestPauseInTrackTailReleasesLiveEntry covers pausing in the last frames of a track, once the live
// stream after it decodes, whose connection closes when the pause starts. The stream becomes the
// paused entry, and resuming connects again.
func TestPauseInTrackTailReleasesLiveEntry(t *testing.T) {
	t.Parallel()

	h := stationHarness(t)
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("song", "station"), 0))

	st := h.play(t, testRate-testAhead/2)
	require.Equal(t, "song", current(&st))
	require.Equal(t, 1, h.opener.tries("station"))

	require.NoError(t, h.c.Pause(ctx))
	awaitClosed(t, h, 2)

	st = h.settle(t)
	assert.Equal(t, StatusPaused, st.Status)
	assert.Equal(t, "station", current(&st))
	assert.Zero(t, st.Position)

	require.NoError(t, h.c.Resume(ctx))
	assert.True(t, new(h.settle(t)).Heard())
	assert.Equal(t, 2, h.opener.tries("station"))
}

// TestPauseWhileLiveEntryOpensAhead covers pausing while the live stream after a track still
// connects. The open is abandoned while paused, so nothing goes stale, and starts anew on resume.
func TestPauseWhileLiveEntryOpensAhead(t *testing.T) {
	t.Parallel()

	h := stationHarness(t)
	ctx := t.Context()

	holdOpens(h.opener, "station")

	opensAhead := func() bool {
		opening := false

		require.NoError(t, h.c.view(ctx, func(context.Context) error {
			opening = h.c.jobs.Ahead() != nil

			return nil
		}))

		return opening
	}

	require.NoError(t, h.c.Play(ctx, items("song", "station"), 0))
	h.await(t, func(st *State) bool { return st.Heard() })

	for range (testRate - testAhead/2) / (testAhead / 2) {
		h.sink.Advance(testAhead / 2)
	}

	require.Eventually(t, opensAhead, eventually, time.Millisecond)

	require.NoError(t, h.c.Pause(ctx))
	assert.False(t, opensAhead(), "nothing connects while paused")

	require.NoError(t, h.c.Resume(ctx))
	assert.True(t, opensAhead(), "resuming connects again")

	release(h.opener, "station")

	st := h.play(t, testAhead)
	assert.Equal(t, "station", current(&st))
	assert.Equal(t, StatusPlaying, st.Status)
}
