// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"errors"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testRate makes one frame one millisecond.
const testRate = 1000

// errBroken is the error seqStream reports when it fails mid-track.
var errBroken = errors.New("broken stream")

// seqStream yields frames whose left channel is the frame index and right channel is the id.
type seqStream struct {
	err     error
	id      float64
	frames  int
	pos     int
	failAt  int
	stalled bool
	closed  bool
}

// Stream writes the next frames, stops at the end or failure point, and writes nothing
// while stalled.
func (s *seqStream) Stream(samples [][2]float64) (int, bool) {
	if s.stalled {
		return 0, true
	}

	end := s.frames
	if s.failAt > 0 {
		end = min(end, s.failAt)
	}

	if s.pos >= end {
		if s.failAt > 0 && s.pos >= s.failAt {
			s.err = errBroken
		}

		return 0, false
	}

	n := min(len(samples), end-s.pos)
	for i := range n {
		samples[i] = [2]float64{float64(s.pos + i), s.id}
	}

	s.pos += n

	return n, true
}

// Err returns the error set when the stream failed.
func (s *seqStream) Err() error { return s.err }

// Len returns the stream length in frames.
func (s *seqStream) Len() int { return s.frames }

// Position returns the next frame index.
func (s *seqStream) Position() int { return s.pos }

// Close records that the stream was closed.
func (s *seqStream) Close() error {
	s.closed = true

	return nil
}

// Seek moves to frame p.
func (s *seqStream) Seek(p int) error {
	s.pos = p

	return nil
}

// seqTrack returns a seekable track with the given length in frames at rate.
func seqTrack(id float64, frames, rate int) (*Track, *seqStream) {
	stream := &seqStream{id: id, frames: frames}
	dec := &Decoded{
		Stream:   stream,
		Format:   beep.Format{SampleRate: beep.SampleRate(rate), NumChannels: 2, Precision: 2},
		Codec:    CodecFLAC,
		Frames:   frames,
		Seekable: true,
	}

	return NewTrack(dec, 1), stream
}

// pull streams total frames in uneven chunks, like a device read loop.
func pull(e *Engine, total int) [][2]float64 {
	out := make([][2]float64, 0, total)
	sizes := []int{7, 1500, 333, 64}

	for i := 0; len(out) < total; i++ {
		buf := make([][2]float64, min(sizes[i%len(sizes)], total-len(out)))
		e.Stream(buf)
		out = append(out, buf...)
	}

	return out
}

// ms converts a frame count at testRate to a duration.
func ms(frames int) time.Duration {
	return time.Duration(frames) * time.Millisecond
}

// TestEngineIdleIsSilent covers that an engine with no track writes silence and reports no
// position or tracks.
func TestEngineIdleIsSilent(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)

	buf := [][2]float64{{1, 1}, {2, 2}}
	e.Stream(buf)

	assert.Equal(t, [][2]float64{{0, 0}, {0, 0}}, buf)
	assert.Equal(t, Position{}, e.Position(0))

	cur, next := e.Tracks()
	assert.Nil(t, cur)
	assert.Nil(t, next)
}

// TestEngineGapless covers that a queued track starts on the frame after the current one ends,
// that finishing signals an event, and that finished tracks are handed back in order.
func TestEngineGapless(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
	trackA, _ := seqTrack(1, 1500, testRate)
	trackB, _ := seqTrack(2, 700, testRate)

	e.Load(trackA, 0)

	cur, next := e.Tracks()
	assert.Same(t, trackA, cur)
	assert.Nil(t, next)

	e.Enqueue(trackB)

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

// TestEnginePosition covers mapping the device's buffered frame count back to the track and
// elapsed time being heard, across a track boundary.
func TestEnginePosition(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
	trackA, _ := seqTrack(1, 1500, testRate)
	trackB, _ := seqTrack(2, 700, testRate)

	e.Load(trackA, 0)
	e.Enqueue(trackB)
	pull(e, 2000)

	// Positions are queried in playback order, as the controller does.
	// tests lists buffered frame counts in playback order and the position each maps to.
	tests := []struct {
		want     Position
		name     string
		buffered int
	}{
		{name: "first track", buffered: 600, want: Position{Track: trackA, Elapsed: ms(1400)}},
		{name: "boundary", buffered: 500, want: Position{Track: trackB, Elapsed: 0}},
		{name: "second track", buffered: 400, want: Position{Track: trackB, Elapsed: ms(100)}},
		{name: "buffered beyond written", buffered: 5000, want: Position{Track: trackB}},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, e.Position(tt.buffered), tt.name)
	}

	pull(e, 500)
	assert.Equal(t, Position{}, e.Position(0), "nothing is heard after the last track")
}

// TestEngineLoadReplaces covers that Load finishes the current and queued tracks, starts the
// new track at its offset, and that loading nil stops playback.
func TestEngineLoadReplaces(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
	trackA, _ := seqTrack(1, 1000, testRate)
	trackB, _ := seqTrack(2, 1000, testRate)
	trackC, streamC := seqTrack(3, 10000, testRate)

	e.Load(trackA, 0)
	e.Enqueue(trackB)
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

// TestEngineSeek covers seeking the current track, clamping to its length, and rejecting
// tracks that are not current or cannot seek.
func TestEngineSeek(t *testing.T) {
	t.Parallel()

	t.Run("moves the current track", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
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

		e := NewEngine(testRate)
		trackA, streamA := seqTrack(1, 2000, testRate)

		e.Load(trackA, 0)
		require.NoError(t, e.Seek(trackA, time.Hour))
		assert.Equal(t, 2000, streamA.pos)

		require.NoError(t, e.Seek(trackA, -time.Second))
		assert.Equal(t, 0, streamA.pos)
	})

	t.Run("rejects a track that is not current", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackB, _ := seqTrack(2, 100, testRate)

		e.Load(trackA, 0)
		require.ErrorIs(t, e.Seek(trackB, 0), ErrNotCurrent)
		require.ErrorIs(t, e.Seek(nil, 0), ErrNotCurrent)
	})

	t.Run("rejects a track that cannot seek", func(t *testing.T) {
		t.Parallel()

		e := NewEngine(testRate)
		trackA, _ := seqTrack(1, 100, testRate)
		trackA.dec.Seekable = false

		e.Load(trackA, 0)
		require.ErrorIs(t, e.Seek(trackA, 0), ErrNotSeekable)
	})
}

// TestEngineResamples covers that a track at half the output rate plays for twice as many
// frames.
func TestEngineResamples(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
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

// TestEngineDecodeErrorEndsTrack covers that a stream error ends the track, starts the next
// one immediately, and reports the error with the finished track.
func TestEngineDecodeErrorEndsTrack(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
	trackA, streamA := seqTrack(1, 1000, testRate)
	trackB, _ := seqTrack(2, 1000, testRate)
	streamA.failAt = 300

	e.Load(trackA, 0)
	e.Enqueue(trackB)

	out := pull(e, 310)
	assert.Equal(t, [2]float64{0, 2}, out[300], "the next track starts where the broken one ends")

	done := e.TakeFinished()
	require.Len(t, done, 1)
	require.ErrorIs(t, done[0].Err, errBroken)
}

// TestEngineStalledStreamDoesNotSpin covers that a stream returning no frames without ending
// is treated as finished rather than looping forever.
func TestEngineStalledStreamDoesNotSpin(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
	trackA, streamA := seqTrack(1, 1000, testRate)
	streamA.stalled = true

	e.Load(trackA, 0)

	out := pull(e, 10)
	assert.Equal(t, [2]float64{}, out[0])
	assert.Len(t, e.TakeFinished(), 1)
}

// TestEngineEventsNeverBlock covers that finish events coalesce in the one-slot channel when
// nobody reads them, so the audio callback never blocks.
func TestEngineEventsNeverBlock(t *testing.T) {
	t.Parallel()

	e := NewEngine(testRate)
	for id := range 5 {
		track, _ := seqTrack(float64(id), 10, testRate)
		e.Enqueue(track)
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
