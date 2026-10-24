// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"testing"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// brokenDecoder is a decoder that panics once it has given some frames, or as it seeks, as a
// decoder of a malformed file may.
type brokenDecoder struct {
	seqStream

	// after is how many frames it gives before it panics.
	after int
}

// Stream gives frames until after, then panics.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: whether the stream goes on.
func (p *brokenDecoder) Stream(samples [][2]float64) (int, bool) {
	if p.pos >= p.after {
		panic("block size 0")
	}

	return p.seqStream.Stream(samples[:min(len(samples), p.after-p.pos)])
}

// Seek panics.
//
// Returns:
//   - error: never.
func (*brokenDecoder) Seek(int) error {
	panic("negative chunk size")
}

// panicTrack returns a track whose decoder panics after a number of frames.
//
// Parameters:
//   - after: the frames before the panic.
//
// Returns:
//   - *Track: the track.
func panicTrack(after int) *Track {
	stream := &brokenDecoder{id: 9, frames: 10 * after, after: after}
	dec := &Decoded{
		Stream:   stream,
		Format:   beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
		Codec:    CodecWAV,
		Frames:   10 * after,
		Seekable: true,
	}

	return NewTrack(dec, 1)
}

// TestGuardedStream covers a decoder that panics: the guard gives nothing more and reports the
// panic as its failure, while a decoder that does not panic passes through as it is.
func TestGuardedStream(t *testing.T) {
	t.Parallel()

	guard := &guarded{src: &brokenDecoder{id: 1, frames: 100, after: 0}, err: nil}
	samples := make([][2]float64, 8)

	for range 2 {
		filled, ok := guard.Stream(samples)
		assert.Zero(t, filled)
		assert.False(t, ok)
		require.ErrorIs(t, guard.Err(), ErrDecoderPanic)
	}

	plain := &guarded{src: &seqStream{id: 1, frames: 4, failAt: 2}, err: nil}
	filled, ok := plain.Stream(samples)
	assert.Equal(t, 2, filled)
	assert.True(t, ok)

	_, ok = plain.Stream(samples)
	assert.False(t, ok)
	require.ErrorIs(t, plain.Err(), errBroken, "the decoder's own failure passes through")
}

// TestEngineDecoderPanic covers a track whose decoder panics mid-track: the track ends with the
// panic as its failure, the next track plays on, the engine streams on afterwards, and a seek
// that panics fails rather than taking the controller down.
func TestEngineDecoderPanic(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
	broken := panicTrack(300)
	next, _ := seqTrack(2, 200, testRate)

	e.Load(broken, 0)
	e.Enqueue(next)

	out := pull(e, 1000)
	assert.Equal(t, [2]float64{299, 9}, out[299])
	assert.Equal(t, [2]float64{0, 2}, out[300], "the next track starts where the broken one ended")

	done := e.TakeFinished()
	require.NotEmpty(t, done)
	assert.Same(t, broken, done[0].Track)
	require.ErrorIs(t, done[0].Err, ErrDecoderPanic)

	seeking := panicTrack(1000)
	e.Load(seeking, 0)
	require.ErrorIs(t, e.Seek(seeking, ms(10)), ErrDecoderPanic)

	pull(e, 100)
}
