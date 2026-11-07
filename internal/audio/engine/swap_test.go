// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
		e.Enqueue(trackB)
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
