// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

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
		e.Enqueue(trackA)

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
		e.Enqueue(trackB)
		e.Enqueue(trackC)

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
		e.Enqueue(trackB)
		e.Enqueue(nil)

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
		e.Enqueue(nil)

		assert.Empty(t, e.TakeFinished())
		assert.Equal(t, Position{}, e.Position(0))
	})
}

// TestEngineEnqueueAt covers a track queued partway through its entry, as an episode that
// resumes is: its position counts from its offset whether it starts at once or follows the
// current track, and a track queued from its start in its place counts from 0.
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
		e.Enqueue(trackC)

		pull(e, 150)
		assert.Equal(t, Position{Track: trackC, Elapsed: ms(50)}, e.Position(0))
	})
}
