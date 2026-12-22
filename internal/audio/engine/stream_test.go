// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"sync"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
)

// TestEngineIdleIsSilent covers that an engine with no track writes silence and reports no
// position or tracks.
func TestEngineIdleIsSilent(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)

	buf := [][2]float64{{1, 1}, {2, 2}}
	e.Stream(buf)

	assert.Equal(t, [][2]float64{{0, 0}, {0, 0}}, buf)
	assert.Equal(t, Position{}, e.Position(0))

	cur, next := e.Tracks()
	assert.Nil(t, cur)
	assert.Nil(t, next)
}

// TestEngineDecodeErrorEndsTrack covers that a stream error ends the track and starts the next
// one on the following frame. The error is reported with the finished track.
func TestEngineDecodeErrorEndsTrack(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	trackA, streamA := seqTrack(1, 1000, testRate)
	trackB, _ := seqTrack(2, 1000, testRate)
	streamA.failAt = 300

	e.Load(trackA, 0)
	e.EnqueueAt(trackB, 0)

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

	e := newEngine(testRate)
	trackA, streamA := seqTrack(1, 1000, testRate)
	streamA.stalled = true

	e.Load(trackA, 0)

	out := pull(e, 10)
	assert.Equal(t, [2]float64{}, out[0])
	assert.Len(t, e.TakeFinished(), 1)
}

// blockingStream is a stream whose first read waits until release closes.
type blockingStream struct {
	*seqStream

	// entered is closed once the first read waits.
	entered chan struct{}
	// release ends the wait.
	release chan struct{}
	// once closes entered once.
	once sync.Once
}

// Stream waits for release on its first call and then streams as seqStream does.
//
// Parameters:
//   - samples: the frames to fill.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream.
func (b *blockingStream) Stream(samples [][2]float64) (int, bool) {
	b.once.Do(func() { close(b.entered) })
	<-b.release

	return b.seqStream.Stream(samples)
}

// TestEngineStreamHoldsNoLockWhileDecoding covers a decoder that waits on the network. The
// controller's calls into the engine still answer while the audio goroutine waits on it. A
// stalled remote track then holds up only its own audio.
func TestEngineStreamHoldsNoLockWhileDecoding(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	track, seq := seqTrack(1, 1000, testRate)
	stream := &blockingStream{seqStream: seq, entered: make(chan struct{}), release: make(chan struct{}), once: sync.Once{}}
	track.dec.Stream = stream

	e.Load(track, 0)

	streamed := make(chan struct{})

	go func() {
		defer close(streamed)

		e.Stream(make([][2]float64, 512))
	}()

	<-stream.entered

	answered := make(chan struct{})

	go func() {
		defer close(answered)

		e.Position(0)
		e.Tracks()
		e.TakeFinished()
		e.SetGain(track, 0.5)
	}()

	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the engine's calls waited on a decoder")
	}

	close(stream.release)
	<-streamed

	cur, _ := e.Tracks()
	assert.Same(t, track, cur)
}

// brokenDecoder is a decoder that panics once it has given some frames, or as it seeks. A decoder
// of a malformed file may do the same.
type brokenDecoder struct {
	seqStream

	// after is how many frames it gives before it panics.
	after int
}

// Stream gives frames until after and then panics.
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

// panicTrack returns a track whose decoder panics once it has decoded a count of frames.
//
// Parameters:
//   - after: the frames before the panic.
//
// Returns:
//   - *Track: the track.
func panicTrack(after int) *Track {
	stream := &brokenDecoder{id: 9, frames: 10 * after, after: after}
	dec := &decode.Decoded{
		Stream:   stream,
		Format:   beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
		Frames:   10 * after,
		Seekable: true,
	}

	return NewTrack(dec, 1)
}

// TestEngineDecoderPanic covers a track whose decoder panics mid-track, which ends with the panic
// as its failure while the next track plays on. A seek that panics fails rather than taking the
// controller down.
func TestEngineDecoderPanic(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	broken := panicTrack(300)
	next, _ := seqTrack(2, 200, testRate)

	e.Load(broken, 0)
	e.EnqueueAt(next, 0)

	out := pull(e, 1000)
	assert.Equal(t, [2]float64{299, 9}, out[299])
	assert.Equal(t, [2]float64{0, 2}, out[300], "the next track starts where the broken one ended")

	done := e.TakeFinished()
	require.NotEmpty(t, done)
	assert.Same(t, broken, done[0].Track)
	require.ErrorContains(t, done[0].Err, "the decoder panicked")

	seeking := panicTrack(1000)
	e.Load(seeking, 0)
	require.ErrorContains(t, e.Seek(seeking, ms(10)), "the decoder panicked")

	pull(e, 100)
}
