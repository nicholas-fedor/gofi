// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// eventually is how long a test waits for the controller to act, such as on a reopen's result.
const eventually = 5 * time.Second

// remoteOpener serves tracks that stream from a server: they cannot seek in place, and they
// open partway through with OpenAt, as the source registry opens remote songs.
type remoteOpener struct {
	*fakeOpener

	// err, when set, is what OpenAt fails with.
	err error
	// gate, when set, holds each OpenAt until the test sends on it or the open is canceled.
	gate chan struct{}
	// started receives the offset of each OpenAt as it starts.
	started chan time.Duration
	// canceled counts the opens that ended because their seek was replaced or abandoned.
	canceled atomic.Int32
	// refuse makes CanOpenAt say no, as for a source that cannot open partway through.
	refuse bool
}

// boundSeqStream is a seqStream that stops once the context it was opened under ends, as a
// remote stream's request does. It then fails with its context's error.
type boundSeqStream struct {
	*seqStream

	// ctx is the context the stream was opened under.
	ctx context.Context //nolint:containedctx // A remote stream lives under the context it opened with.
}

// newRemote returns an opener of remote tracks with the given lengths in frames.
func newRemote(frames map[string]int) *remoteOpener {
	fake := &fakeOpener{frames: frames, remote: make(map[string]bool, len(frames))}
	for ref := range frames {
		fake.remote[ref] = true
	}

	return &remoteOpener{fakeOpener: fake, started: make(chan time.Duration, 8)}
}

// CanOpenAt reports whether the opener can open items partway through.
func (r *remoteOpener) CanOpenAt(*queue.Item) bool { return !r.refuse }

// OpenAt opens item with its stream moved to offset, after the gate when there is one.
func (r *remoteOpener) OpenAt(ctx context.Context, item *queue.Item, offset time.Duration) (*decode.Decoded, time.Duration, error) {
	r.started <- offset

	if r.gate != nil {
		select {
		case <-r.gate:
		case <-ctx.Done():
			r.canceled.Add(1)

			return nil, 0, ctx.Err()
		}
	}

	if r.err != nil {
		return nil, 0, r.err
	}

	dec, err := r.Open(ctx, item)
	if err != nil {
		return nil, 0, err
	}

	stream, ok := dec.Stream.(*seqStream)
	if !ok {
		return nil, 0, errMissing
	}

	stream.pos = int(offset / time.Millisecond)
	dec.Stream = &boundSeqStream{seqStream: stream, ctx: ctx}

	return dec, offset, nil
}

// Stream stops once the context ends.
func (b *boundSeqStream) Stream(samples [][2]float64) (int, bool) {
	if b.ctx.Err() != nil {
		return 0, false
	}

	return b.seqStream.Stream(samples)
}

// Err returns the context's error once it ends.
func (b *boundSeqStream) Err() error { return b.ctx.Err() }

// startRemote plays remote tracks a and b from the start and plays 100 ms of a.
func startRemote(t *testing.T, remote *remoteOpener) *harness {
	t.Helper()

	h := newHarnessFor(t, remote, remote.fakeOpener)
	require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
	h.play(t, 100)

	return h
}

// seekAsync seeks on a goroutine of its own and returns the channel its result arrives on.
func seekAsync(t *testing.T, h *harness, pos time.Duration) <-chan error {
	t.Helper()

	result := make(chan error, 1)

	go func() { result <- h.c.Seek(t.Context(), pos) }()

	return result
}

// TestSeekReopensRemote covers a seek in a track that cannot seek in place:
//   - the track reopens at the new position.
//   - the call returns once it plays.
//   - the position follows, and the heard frames come from the new position.
//   - the next track stays queued.
//   - the replaced track is closed.
func TestSeekReopensRemote(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 5000, "b": 1000})
	h := startRemote(t, remote)

	require.NoError(t, h.c.Seek(t.Context(), 2*time.Second))
	assert.Equal(t, 2*time.Second, <-remote.started)

	st := h.settle(t)
	assert.Equal(t, "a", current(&st))
	assert.Equal(t, 2*time.Second, st.Position)
	assert.Equal(t, 5*time.Second, st.Duration)
	assert.Equal(t, st.Queue[1].ID, h.queuedNext(t), "the next track stays queued")

	out := h.sink.Advance(10)
	require.Len(t, out, 10)
	assert.InDelta(t, 2000, out[0][0], 0)

	st = h.play(t, 100)
	assert.Equal(t, 2110*time.Millisecond, st.Position)

	// The replaced track closes on a worker, off the controller goroutine.
	require.Eventually(t, func() bool {
		opened, closed := h.opener.counts()

		return opened-2 == closed
	}, eventually, time.Millisecond, "the replaced track is closed, the reopened and next ones play on")
}

// TestRapidSeeksCancel covers seeks that come faster than the server answers, as a held key
// sends them. Each seek cancels the request of the one before, which returns quietly. The
// position shows the latest target at once. Only the last seek's track plays.
func TestRapidSeeksCancel(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 5000, "b": 1000})
	remote.gate = make(chan struct{})
	h := startRemote(t, remote)

	first := seekAsync(t, h, time.Second)
	assert.Equal(t, time.Second, <-remote.started)

	st := h.settle(t)
	assert.Equal(t, time.Second, st.Position, "the position shows the pending seek")

	second := seekAsync(t, h, 3*time.Second)
	assert.Equal(t, 3*time.Second, <-remote.started)
	require.NoError(t, <-first, "a replaced seek returns quietly")

	require.Eventually(t, func() bool { return remote.canceled.Load() == 1 }, eventually, time.Millisecond,
		"the replaced seek's request is canceled")

	st = h.play(t, 50)
	assert.Equal(t, 3*time.Second, st.Position, "the latest target shows while the track reopens")

	remote.gate <- struct{}{}
	require.NoError(t, <-second)

	st = h.settle(t)
	assert.Equal(t, 3*time.Second, st.Position)

	out := h.sink.Advance(1)
	require.Len(t, out, 1)
	assert.InDelta(t, 3000, out[0][0], 0, "only the last seek's track plays")
}

// TestSeekReopenFails covers a reopen that fails. The seek returns the failure, and the track
// plays on where it was. The state shows no error, since the caller has it.
func TestSeekReopenFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// err is the failure.
		err error
	}{
		{name: "server cannot seek", err: audio.ErrNotSeekable},
		{name: "request failed", err: errMissing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			remote := newRemote(map[string]int{"a": 5000, "b": 1000})
			remote.err = tt.err
			h := startRemote(t, remote)

			require.ErrorIs(t, h.c.Seek(t.Context(), 2*time.Second), tt.err)

			st := h.settle(t)
			assert.Equal(t, 100*time.Millisecond, st.Position, "the position snaps back")
			require.NoError(t, st.Err)
		})
	}
}

// TestSeekNotReopenable covers a track whose source cannot open it partway through: the seek
// fails at once without a request, as it does for a track that cannot seek.
func TestSeekNotReopenable(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 5000, "b": 1000})
	remote.refuse = true
	h := startRemote(t, remote)

	require.ErrorIs(t, h.c.Seek(t.Context(), 2*time.Second), audio.ErrNotSeekable)
	assert.Empty(t, remote.started)
}

// TestReopenAbandonedOnTrackChange covers a track change while a seek waits for its track to
// reopen: the seek is abandoned with its request canceled, and the new track plays.
func TestReopenAbandonedOnTrackChange(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 5000, "b": 1000})
	remote.gate = make(chan struct{})
	h := startRemote(t, remote)

	pending := seekAsync(t, h, 2*time.Second)
	<-remote.started

	require.NoError(t, h.c.Next(t.Context()))
	require.ErrorIs(t, <-pending, engine.ErrNotCurrent)

	require.Eventually(t, func() bool { return remote.canceled.Load() == 1 }, eventually, time.Millisecond)

	st := h.settle(t)
	assert.Equal(t, "b", current(&st))
	assert.Zero(t, st.Position)
}

// TestShutdownAbandonsReopen covers the controller stopping while a seek waits. The seek returns
// and its request is canceled. Every track is closed.
func TestShutdownAbandonsReopen(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 5000, "b": 1000})
	remote.gate = make(chan struct{})
	h := startRemote(t, remote)

	pending := seekAsync(t, h, 2*time.Second)
	<-remote.started

	h.stop()

	require.ErrorIs(t, <-pending, ErrClosed)
	assert.Equal(t, int32(1), remote.canceled.Load())
}

// TestPrevRestartsRemote covers Prev more than 3 seconds into a remote track: the track
// reopens at its start without the caller waiting.
func TestPrevRestartsRemote(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 10000, "b": 1000})
	h := startRemote(t, remote)

	h.play(t, 4000)
	require.NoError(t, h.c.Prev(t.Context()))
	assert.Equal(t, time.Duration(0), <-remote.started)

	h.waitState(t, func(st *State) bool { return st.Position == 0 && current(st) == "a" })
}

// TestResumeRemoteAtSavedPosition covers resuming a restored queue whose current entry is a
// remote track: it opens partway through at the saved position.
func TestResumeRemoteAtSavedPosition(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 5000})
	h := newHarnessFor(t, remote, remote.fakeOpener)

	saved := &queue.Saved{Items: items("a"), Order: []int{0}, Current: 0, Position: 2 * time.Second, Volume: 1}
	require.NoError(t, h.c.Restore(t.Context(), saved))
	require.NoError(t, h.c.Resume(t.Context()))
	assert.Equal(t, 2*time.Second, <-remote.started)

	st := h.settle(t)
	assert.Equal(t, StatusPlaying, st.Status)
	assert.Equal(t, 2*time.Second, st.Position)
}

// TestResumeRemoteSlowly covers a remote track that takes long to open partway through, as a
// media server waking up does. The open runs off the controller goroutine, so the controller
// answers meanwhile. The track shows as current and loading at the saved position. A pause made
// meanwhile holds once it opens.
func TestResumeRemoteSlowly(t *testing.T) {
	t.Parallel()

	remote := newRemote(map[string]int{"a": 5000})
	remote.gate = make(chan struct{})
	h := newHarnessFor(t, remote, remote.fakeOpener)

	saved := &queue.Saved{Items: items("a"), Order: []int{0}, Current: 0, Position: 2 * time.Second, Volume: 1}
	require.NoError(t, h.c.Restore(t.Context(), saved))
	require.NoError(t, h.c.Resume(t.Context()))
	assert.Equal(t, 2*time.Second, <-remote.started)

	ctx, cancel := context.WithTimeout(t.Context(), atOnce)
	defer cancel()

	st, err := h.c.State(ctx)
	require.NoError(t, err)
	assert.True(t, st.Loading)
	assert.Equal(t, "a", current(&st))
	assert.Equal(t, 2*time.Second, st.Position, "the position is where the track resumes")

	require.NoError(t, h.c.Pause(ctx))

	remote.gate <- struct{}{}

	st = h.settle(t)
	assert.False(t, st.Loading)
	assert.Equal(t, StatusPaused, st.Status)
	assert.Equal(t, 2*time.Second, st.Position)
	assert.Zero(t, st.Seeks, "the track opened where the state showed it")
	assert.Zero(t, remote.canceled.Load(), "the open was not abandoned")
}

// panicReopener is an opener whose opens partway through panic, as a decoder of a malformed file
// may.
type panicReopener struct {
	fakeOpener
}

// CanOpenAt reports that every item reopens.
//
// Returns:
//   - bool: always true.
func (*panicReopener) CanOpenAt(*queue.Item) bool { return true }

// OpenAt panics.
//
// Returns:
//   - *decode.Decoded: never.
//   - [time.Duration]: never.
//   - error: never.
func (*panicReopener) OpenAt(context.Context, *queue.Item, time.Duration) (*decode.Decoded, time.Duration, error) {
	panic("negative chunk size")
}

// TestReopenGuarded covers a seek whose open panics: it fails as an open does, rather than
// taking the controller down.
func TestReopenGuarded(t *testing.T) {
	t.Parallel()

	item := queue.Item{Source: "local", Ref: "a"}

	dec, start, err := reopenGuarded(t.Context(), &panicReopener{}, &item, time.Second)
	require.ErrorIs(t, err, ErrOpenPanic)
	assert.Nil(t, dec)
	assert.Zero(t, start)
}
