// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEngineEnqueue covers Enqueue when idle, when a track is already queued, and with nil.
func TestEngineEnqueue(t *testing.T) {
	t.Parallel()

	t.Run("starts immediately when idle", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		pull(e, 50)

		trackA, _ := seqTrack(1, 100, testRate)
		e.EnqueueAt(trackA, 0)

		out := pull(e, 10)
		assert.Equal(t, [2]float64{0, 1}, out[0])
		assert.Equal(t, Position{Track: trackA, Elapsed: ms(10)}, e.Position(0))
	})

	t.Run("replaces the queued track", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackB, _ := seqTrack(2, 100, testRate)
		trackC, _ := seqTrack(3, 100, testRate)

		e.Load(trackA, 0)
		e.EnqueueAt(trackB, 0)
		e.EnqueueAt(trackC, 0)

		done := e.TakeFinished()
		require.Len(t, done, 1)
		assert.Same(t, trackB, done[0].Track)

		out := pull(e, 150)
		assert.Equal(t, [2]float64{0, 3}, out[100])
	})

	t.Run("nil drops the queued track", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackB, _ := seqTrack(2, 100, testRate)

		e.Load(trackA, 0)
		e.EnqueueAt(trackB, 0)
		e.EnqueueAt(nil, 0)

		_, next := e.Tracks()
		assert.Nil(t, next)

		done := e.TakeFinished()
		require.Len(t, done, 1)
		assert.Same(t, trackB, done[0].Track)

		out := pull(e, 150)
		assert.Equal(t, [2]float64{}, out[100])
	})

	t.Run("nil when idle does nothing", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		e.EnqueueAt(nil, 0)

		assert.Empty(t, e.TakeFinished())
		assert.Equal(t, Position{}, e.Position(0))
	})
}

// TestEngineEnqueueAt covers a track queued partway through its entry, as an episode that
// resumes is. Its position counts from its offset whether it starts at once or follows the
// current track. A track queued from its start in its place counts from 0.
func TestEngineEnqueueAt(t *testing.T) {
	t.Parallel()

	t.Run("starts immediately when idle", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, streamA := seqTrack(1, 5000, testRate)
		streamA.pos = 2000

		e.EnqueueAt(trackA, 2*time.Second)

		out := pull(e, 10)
		assert.Equal(t, [2]float64{2000, 1}, out[0])
		assert.Equal(t, Position{Track: trackA, Elapsed: ms(2010)}, e.Position(0))
	})

	t.Run("follows the current track", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackB, streamB := seqTrack(2, 5000, testRate)
		streamB.pos = 2000

		e.Load(trackA, 0)
		e.EnqueueAt(trackB, 2*time.Second)

		out := pull(e, 150)
		assert.Equal(t, [2]float64{99, 1}, out[99], "a plays to its last frame")
		assert.Equal(t, [2]float64{2000, 2}, out[100], "b follows on the next frame, partway through")
		assert.Equal(t, Position{Track: trackB, Elapsed: ms(2050)}, e.Position(0))
	})

	t.Run("a track queued in its place starts from 0", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackB, _ := seqTrack(2, 5000, testRate)
		trackC, _ := seqTrack(3, 5000, testRate)

		e.Load(trackA, 0)
		e.EnqueueAt(trackB, 2*time.Second)
		e.EnqueueAt(trackC, 0)

		pull(e, 150)
		assert.Equal(t, Position{Track: trackC, Elapsed: ms(50)}, e.Position(0))
	})
}

// TestEngineSwap covers replacing the current track with one opened at an offset, as a remote
// seek does. The replacement plays at once from its own first frame, and the position counts
// from the offset. The queued next track stays queued, and the replaced track is handed back.
func TestEngineSwap(t *testing.T) {
	t.Parallel()

	t.Run("replaces the current track and keeps the next", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 2000, testRate)
		trackB, _ := seqTrack(2, 500, testRate)
		reopened, _ := seqTrack(3, 1000, testRate)

		e.Load(trackA, 0)
		e.EnqueueAt(trackB, 0)
		pull(e, 100)

		require.NoError(t, e.Swap(trackA, reopened, ms(1000)))
		assert.Equal(t, Position{Track: reopened, Elapsed: ms(1000)}, e.Position(0))

		cur, next := e.Tracks()
		assert.Same(t, reopened, cur)
		assert.Same(t, trackB, next)

		out := pull(e, 1001)
		assert.Equal(t, [2]float64{0, 3}, out[0])
		assert.Equal(t, [2]float64{0, 2}, out[1000], "the next track follows the reopened one")

		done := e.TakeFinished()
		require.NotEmpty(t, done)
		assert.Same(t, trackA, done[0].Track)
	})

	t.Run("rejects a track that is not current", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackB, _ := seqTrack(2, 100, testRate)
		reopened, _ := seqTrack(3, 100, testRate)

		e.Load(trackA, 0)
		require.ErrorIs(t, e.Swap(trackB, reopened, 0), ErrNotCurrent)
		require.ErrorIs(t, e.Swap(nil, reopened, 0), ErrNotCurrent)

		cur, _ := e.Tracks()
		assert.Same(t, trackA, cur)
	})
}
