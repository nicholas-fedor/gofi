// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
)

// TestFailedPlayStopsHeardTrack covers playing an entry that fails to open while another track
// plays: the track playing stops at once instead of playing on out of sight, and once the open
// fails, the failed entry is current, stopped, with its failure in the state.
func TestFailedPlayStopsHeardTrack(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 10000})
	require.NoError(t, h.c.Play(ctx, items("a"), 0))
	require.Equal(t, "a", current(new(h.play(t, 100))))

	require.NoError(t, h.c.Play(ctx, items("gone"), 0))

	st := h.settle(t)
	require.ErrorIs(t, st.Err, errMissing)

	var failure *PlayError
	require.ErrorAs(t, st.Err, &failure)
	assert.Equal(t, "gone", failure.Title)

	st = h.play(t, 100)
	assert.Equal(t, StatusStopped, st.Status)
	assert.Equal(t, "gone", current(&st), "the failed entry is current")
	assert.Zero(t, st.Position)
	require.ErrorIs(t, st.Err, errMissing)
	assert.False(t, h.sink.Playing(), "the old track stopped")

	err := h.c.view(ctx, func(context.Context) error {
		cur, next := h.c.engine.Tracks()
		assert.Nil(t, cur, "no track is loaded")
		assert.Nil(t, next)

		return nil
	})
	require.NoError(t, err)
}

// TestFailedPlayTriesNext covers the entries after one that fails to open: they are tried in
// play order until one opens, and playback gives up at the end of the queue, back at the entry
// it started from, or after maxFailures entries in a row failed.
func TestFailedPlayTriesNext(t *testing.T) {
	t.Parallel()

	t.Run("the next entry that opens plays", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 10000, "b": 10000})
		require.NoError(t, h.c.Play(ctx, items("a"), 0))
		require.NoError(t, h.c.Play(ctx, items("gone", "b"), 0))

		st := h.settle(t)
		assert.Equal(t, StatusPlaying, st.Status)
		assert.Equal(t, "b", current(&st))

		var failure *PlayError
		require.ErrorAs(t, st.Err, &failure, "the skipped entry's failure shows while the next one plays")
		assert.Equal(t, "gone", failure.Title)
	})

	t.Run("a paused start stays paused", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 10000, "c": 10000})
		require.NoError(t, h.c.Play(ctx, items("a", "gone", "c"), 0))
		require.NoError(t, h.c.Pause(ctx))

		st := h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Queue[0].ID))

		st = h.settle(t)
		assert.Equal(t, StatusPaused, st.Status)
		assert.Equal(t, "c", current(&st))
		require.ErrorIs(t, st.Err, errMissing)
	})

	tests := []struct {
		name   string
		queue  []string
		tried  map[string]int
		repeat Repeat
		start  int
	}{
		{
			name: "end of the queue", queue: []string{"b", "gone1", "gone2"}, start: 1, repeat: RepeatOff,
			tried: map[string]int{"gone1": 1, "gone2": 1, "b": 0},
		},
		{
			name: "back at the start", queue: []string{"gone1", "gone2"}, start: 0, repeat: RepeatAll,
			tried: map[string]int{"gone1": 1, "gone2": 1},
		},
		{
			name: "too many in a row", queue: []string{"g1", "g2", "g3", "g4", "g5", "g6", "b"}, start: 0,
			repeat: RepeatOff, tried: map[string]int{"g1": 1, "g5": 1, "g6": 0, "b": 0},
		},
	}

	for _, tt := range tests {
		t.Run("gives up at the "+tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			h := newHarness(t, map[string]int{"b": 10000})
			require.NoError(t, h.c.SetRepeat(ctx, tt.repeat))

			require.NoError(t, h.c.Play(ctx, items(tt.queue...), tt.start))

			st := h.settle(t)
			require.ErrorIs(t, st.Err, errMissing)

			var failure *PlayError
			require.ErrorAs(t, st.Err, &failure)
			assert.Equal(t, tt.queue[tt.start], failure.Title, "the failure names the chosen entry first")

			assert.Equal(t, StatusStopped, st.Status)
			assert.Equal(t, tt.queue[tt.start], current(&st), "the chosen entry stays current")

			for ref, want := range tt.tried {
				assert.Equal(t, want, h.opener.tries(ref), ref)
			}
		})
	}
}

// TestSkippedFailures covers the entries auto advance skips: their failure shows once playback
// reaches the entry after them, the entry is not opened again on every command, and the
// failure clears once playback moves on.
func TestSkippedFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 100, "c": 100, "d": 100})
	require.NoError(t, h.c.Play(ctx, items("a", "gone", "c", "d"), 0))

	for range 3 {
		require.NoError(t, h.c.SetVolume(ctx, 0.5))
	}

	st := h.settle(t)
	assert.Equal(t, "a", current(&st))
	require.NoError(t, st.Err, "nothing has failed that the listener heard")
	assert.Equal(t, 1, h.opener.tries("gone"), "a failed entry is not opened again on every command")

	st = h.play(t, 150)
	assert.Equal(t, "c", current(&st))
	require.ErrorIs(t, st.Err, errMissing, "the skip shows once playback reaches the entry after it")

	st = h.play(t, 100)
	assert.Equal(t, "d", current(&st))
	require.NoError(t, st.Err, "the failure clears once playback moves on")
}

// TestStaleErrorClears covers every way the current entry changes clearing a failure that no
// longer applies.
func TestStaleErrorClears(t *testing.T) {
	t.Parallel()

	tests := []struct {
		act  func(ctx context.Context, h *harness, st *State) error
		name string
	}{
		{
			name: "jump",
			act: func(ctx context.Context, h *harness, st *State) error {
				return h.c.Jump(ctx, st.Queue[2].ID)
			},
		},
		{
			name: "remove the current entry at the end",
			act: func(ctx context.Context, h *harness, st *State) error {
				return h.c.Remove(ctx, st.Queue[st.Index()].ID)
			},
		},
		{
			name: "restore",
			act: func(ctx context.Context, h *harness, st *State) error {
				saved := st.Saved()

				return h.c.Restore(ctx, &saved)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			h := newHarness(t, map[string]int{"b": 10000, "c": 10000})
			require.NoError(t, h.c.Play(ctx, items("gone", "b", "c"), 0))

			st := h.settle(t)
			require.ErrorIs(t, st.Err, errMissing)
			require.NoError(t, tt.act(ctx, h, &st))
			require.NoError(t, h.settle(t).Err)
		})
	}
}

// TestResumeAtOffsetItCannotReach covers resuming a restored entry that cannot start at its
// saved position, such as a station, a stream that cannot seek, or a server song its server
// cannot open partway through: it plays from its start with the length it has, rather than
// failing, whether entries follow it or not.
func TestResumeAtOffsetItCannotReach(t *testing.T) {
	t.Parallel()

	// openers lists how each kind of entry is served, and whether it reopens partway through.
	openers := []struct {
		open func(frames map[string]int) (Opener, *fakeOpener)
		name string
	}{
		{
			name: "a stream that cannot seek",
			open: func(frames map[string]int) (Opener, *fakeOpener) {
				fake := &fakeOpener{frames: frames, remote: map[string]bool{"a": true}}

				return fake, fake
			},
		},
		{
			name: "a server that cannot open partway through",
			open: func(frames map[string]int) (Opener, *fakeOpener) {
				remote := newRemote(frames)
				remote.err = fmt.Errorf("open at offset: %w", decode.ErrNotSeekable)

				return remote, remote.fakeOpener
			},
		},
	}

	for _, kind := range openers {
		for _, queued := range [][]string{{"a", "b"}, {"a"}} {
			t.Run(fmt.Sprintf("%s with %d queued", kind.name, len(queued)), func(t *testing.T) {
				t.Parallel()

				opener, fake := kind.open(map[string]int{"a": 5000, "b": 1000})
				h := newHarnessFor(t, opener, fake)

				saved := &Saved{
					Items: items(queued...), Order: []int{0, 1}[:len(queued)], Current: 0,
					Position: 2 * time.Second, Volume: 1,
				}
				require.NoError(t, h.c.Restore(t.Context(), saved))
				require.NoError(t, h.c.Resume(t.Context()))

				st := h.settle(t)
				assert.Equal(t, "a", current(&st), "the entry is not skipped")
				assert.True(t, st.Heard())
				require.NoError(t, st.Err, "an offset the entry cannot reach is no failure")
				assert.Zero(t, st.Position, "the entry plays from its start")
				assert.Equal(t, 5*time.Second, st.Duration)

				out := h.sink.Advance(1)
				require.Len(t, out, 1)
				assert.InDelta(t, 0, out[0][0], 0)
			})
		}
	}
}

// TestResumeRetriesFailedEntry covers resuming after playback gave up: the failed entry is
// tried again, so a file whose permissions were fixed plays.
func TestResumeRetriesFailedEntry(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{})
	require.NoError(t, h.c.Play(ctx, items("gone"), 0))
	require.ErrorIs(t, h.settle(t).Err, errMissing)

	h.opener.mu.Lock()
	h.opener.frames["gone"] = 10000
	h.opener.mu.Unlock()

	require.NoError(t, h.c.Resume(ctx))

	st := h.settle(t)
	assert.Equal(t, StatusPlaying, st.Status)
	assert.Equal(t, "gone", current(&st))
	require.NoError(t, st.Err)
	assert.Equal(t, 2, h.opener.tries("gone"))
}

// TestFailed covers reading the failed entries out of a state's error: one failure, several
// joined in order, a failure wrapped once more, and errors that name no entry.
func TestFailed(t *testing.T) {
	t.Parallel()

	first := &PlayError{Err: errMissing, Op: "open", Title: "gone", ID: 3}
	second := &PlayError{Err: errMissing, Op: "play", Title: "lost", ID: 7}

	for name, tc := range map[string]struct {
		err  error
		want []uint64
	}{
		"none":    {err: nil, want: nil},
		"other":   {err: errMissing, want: nil},
		"one":     {err: first, want: []uint64{3}},
		"joined":  {err: joined([]error{first, errMissing, second}), want: []uint64{3, 7}},
		"wrapped": {err: fmt.Errorf("play: %w", second), want: []uint64{7}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, Failed(tc.err))
		})
	}
}

// TestOpenPanicFailsEntry covers an entry whose open panics, as a decoder of a malformed file
// may: the entry fails as any open does, named in the state's error, and the entry after it
// plays.
func TestOpenPanicFailsEntry(t *testing.T) {
	t.Parallel()

	opener := &fakeOpener{frames: map[string]int{"a": 100}, panics: map[string]bool{"boom": true}}
	h := newHarnessFor(t, opener, opener)

	require.NoError(t, h.c.Play(t.Context(), items("boom", "a"), 0))

	st := h.settle(t)
	assert.Equal(t, "a", current(&st))
	require.ErrorIs(t, st.Err, ErrOpenPanic)

	failure, ok := errors.AsType[*PlayError](st.Err)
	require.True(t, ok)
	assert.Equal(t, "boom", failure.Title)
}
