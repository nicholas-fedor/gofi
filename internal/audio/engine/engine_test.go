// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
)

// TestEngineGapless covers that a queued track starts on the frame after the current one ends.
// It also covers that finishing signals an event and that finished tracks are handed back in
// order.
func TestEngineGapless(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	trackA, _ := seqTrack(1, 1500, testRate)
	trackB, _ := seqTrack(2, 700, testRate)

	e.Load(trackA, 0)

	cur, next := e.Tracks()
	assert.Same(t, trackA, cur)
	assert.Nil(t, next)

	e.EnqueueAt(trackB, 0)

	cur, next = e.Tracks()
	assert.Same(t, trackA, cur)
	assert.Same(t, trackB, next)

	out := pull(e, 3000)

	for i, frame := range out {
		switch {
		case i < 1500:
			require.Equal(t, [2]float64{float64(i), 1}, frame, "frame %d", i)
		case i < 2200:
			require.Equal(t, [2]float64{float64(i - 1500), 2}, frame, "frame %d", i)
		default:
			require.Equal(t, [2]float64{}, frame, "frame %d", i)
		}
	}

	select {
	case <-e.Events():
	default:
		t.Fatal("finishing tracks signals an event")
	}

	done := e.TakeFinished()
	require.Len(t, done, 2)
	assert.Same(t, trackA, done[0].Track)
	assert.Same(t, trackB, done[1].Track)
	require.NoError(t, done[0].Err)
	assert.Empty(t, e.TakeFinished())
}

// TestEnginePosition covers mapping the device's buffered frame count back to the track and elapsed
// time being heard, across a track boundary.
func TestEnginePosition(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	trackA, _ := seqTrack(1, 1500, testRate)
	trackB, _ := seqTrack(2, 700, testRate)

	e.Load(trackA, 0)
	e.EnqueueAt(trackB, 0)
	pull(e, 2000)

	// tests lists buffered frame counts in playback order and the position each maps to.
	tests := []struct {
		want     Position
		name     string
		buffered int
	}{
		{name: "first track", buffered: 600, want: Position{Track: trackA, Elapsed: ms(1400)}},
		{name: "boundary", buffered: 500, want: Position{Track: trackB, Elapsed: 0}},
		{name: "second track", buffered: 400, want: Position{Track: trackB, Elapsed: ms(100)}},
		{name: "buffered beyond written", buffered: 5000, want: Position{Track: trackA, Elapsed: 0}},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, e.Position(tt.buffered), tt.name)
	}

	pull(e, 500)
	assert.Equal(t, Position{}, e.Position(0), "nothing is heard after the last track")
}

// TestEnginePositionStaleBuffered covers a position asked with a buffered count read before the
// sink pulled more frames. That count puts the boundary between two tracks behind it for one call.
// The next call, with the count as it is, still finds the first track being heard.
func TestEnginePositionStaleBuffered(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	trackA, _ := seqTrack(1, 1500, testRate)
	trackB, _ := seqTrack(2, 700, testRate)

	e.Load(trackA, 0)
	e.EnqueueAt(trackB, 0)
	pull(e, 2000)

	assert.Equal(t, Position{Track: trackA, Elapsed: ms(1400)}, e.Position(600), "the sink holds 600 frames")
	assert.Equal(t, Position{Track: trackB, Elapsed: ms(100)}, e.Position(400), "a count read before a pull")
	assert.Equal(t, Position{Track: trackA, Elapsed: ms(1400)}, e.Position(600), "the count as it is")
}

// TestEngineLoadReplaces covers that Load finishes the current and queued tracks and starts the new
// track at its offset, and that loading nil stops playback.
func TestEngineLoadReplaces(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	trackA, _ := seqTrack(1, 1000, testRate)
	trackB, _ := seqTrack(2, 1000, testRate)
	trackC, streamC := seqTrack(3, 10000, testRate)

	e.Load(trackA, 0)
	e.EnqueueAt(trackB, 0)
	pull(e, 100)

	streamC.pos = 5000

	e.Load(trackC, 5*time.Second)

	done := e.TakeFinished()
	require.Len(t, done, 2)
	assert.Same(t, trackA, done[0].Track)
	assert.Same(t, trackB, done[1].Track)

	out := pull(e, 10)
	assert.Equal(t, [2]float64{5000, 3}, out[0])
	assert.Equal(t, Position{Track: trackC, Elapsed: ms(5010)}, e.Position(0))

	e.Load(nil, 0)
	assert.Equal(t, [2]float64{}, pull(e, 1)[0])
	assert.Equal(t, Position{}, e.Position(0))
}

// TestEngineSeek covers seeking the current track and clamping to its length. It also covers
// rejecting tracks that are not current or cannot seek.
func TestEngineSeek(t *testing.T) {
	t.Parallel()

	t.Run("moves the current track", func(t *testing.T) {
		t.Parallel()

		e := newEngine(testRate)
		trackA, _ := seqTrack(1, 2000, testRate)

		e.Load(trackA, 0)
		pull(e, 100)

		require.NoError(t, e.Seek(trackA, ms(1000)))
		assert.Equal(t, Position{Track: trackA, Elapsed: ms(1000)}, e.Position(0))

		out := pull(e, 1)
		assert.Equal(t, [2]float64{1000, 1}, out[0])
	})

	t.Run("clamps to the track length", func(t *testing.T) {
		t.Parallel()

		e := newEngine(testRate)
		trackA, streamA := seqTrack(1, 2000, testRate)

		e.Load(trackA, 0)
		require.NoError(t, e.Seek(trackA, time.Hour))
		assert.Equal(t, 2000, streamA.pos)

		require.NoError(t, e.Seek(trackA, -time.Second))
		assert.Equal(t, 0, streamA.pos)
	})

	t.Run("rejects a track that is not current", func(t *testing.T) {
		t.Parallel()

		e := newEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackB, _ := seqTrack(2, 100, testRate)

		e.Load(trackA, 0)
		require.ErrorIs(t, e.Seek(trackB, 0), ErrNotCurrent)
		require.ErrorIs(t, e.Seek(nil, 0), ErrNotCurrent)
	})

	t.Run("rejects a track that cannot seek", func(t *testing.T) {
		t.Parallel()

		e := newEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackA.dec.Seekable = false

		e.Load(trackA, 0)
		require.ErrorIs(t, e.Seek(trackA, 0), audio.ErrNotSeekable)
	})
}

// TestEngineResamples covers that a track at half the output rate plays for twice as many
// frames.
func TestEngineResamples(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	trackA, _ := seqTrack(1, 500, testRate/2)

	e.Load(trackA, 0)

	out := pull(e, 1100)

	audible := 0

	for _, frame := range out {
		if frame[1] != 0 {
			audible++
		}
	}

	assert.InDelta(t, 1000, audible, 10, "a half-rate track plays for twice as many frames")
	assert.Equal(t, Position{}, e.Position(0))
}

// TestEngineEventsNeverBlock covers that finish events coalesce in the one-slot channel when nobody
// reads them, so the audio callback never blocks.
func TestEngineEventsNeverBlock(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	for id := range 5 {
		track, _ := seqTrack(float64(id), 10, testRate)
		e.EnqueueAt(track, 0)
		pull(e, 20)
	}

	assert.Len(t, e.Events(), 1, "pending events coalesce")
	assert.Len(t, e.TakeFinished(), 5)
}

// TestTrackClose covers that closing a track closes its stream and that Decoded returns it.
func TestTrackClose(t *testing.T) {
	t.Parallel()

	track, stream := seqTrack(1, 10, testRate)
	require.NoError(t, track.Close())
	assert.True(t, stream.closed)
	assert.Same(t, stream, track.Decoded().Stream)
}

// waitingRedialer redials a live stream only once its context ends, and leaves it reconnecting
// until then.
type waitingRedialer struct{}

// Redial waits for ctx to end.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - decode.Feed: always the zero Feed.
//   - error: the context's error.
func (waitingRedialer) Redial(ctx context.Context) (decode.Feed, error) {
	<-ctx.Done()

	return decode.Feed{}, ctx.Err()
}

// TestTrackReconnecting covers that a track reports reconnecting only for a live stream that is
// redialing.
func TestTrackReconnecting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ended := &seqStream{id: 1, frames: 0}
		first := decode.Feed{
			Decoded: &decode.Decoded{
				Stream: ended, Format: beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
			},
			Stop: nil,
		}
		live := NewTrack(decode.NewLive(t.Context(), first, waitingRedialer{}), 1)

		synctest.Wait()
		assert.True(t, live.Reconnecting())
		require.NoError(t, live.Close())

		plain, _ := seqTrack(1, 10, testRate)
		assert.False(t, plain.Reconnecting())
	})
}
