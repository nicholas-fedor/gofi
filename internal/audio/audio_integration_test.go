// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
)

// Output settings and fixture lengths shared by the integration tests.
const (
	// outRate is the device sample rate the engine plays at.
	outRate = 44100
	// readAhead matches a 150 ms sink buffer at 44.1 kHz.
	readAhead = 6615
	// fixtureFrames is the length of the 0.5 s fixtures at 44.1 kHz.
	fixtureFrames = 22050
)

// openTrack decodes the named testdata file into a track, failing the test on error.
func openTrack(t *testing.T, name string) *audio.Track {
	t.Helper()

	f, err := os.Open(filepath.Join("testdata", name))
	require.NoError(t, err)

	dec, err := decode.Decode(t.Context(), f, codecs.ForName(name))
	require.NoError(t, err)

	return audio.NewTrack(dec, 1)
}

// closeFinished closes every track the engine has finished and returns how many it closed.
func closeFinished(t *testing.T, engine *audio.Engine) int {
	t.Helper()

	done := engine.TakeFinished()
	for _, f := range done {
		require.NoError(t, f.Track.Close())
	}

	return len(done)
}

// elapsedFrames converts a position to frames at the 44.1 kHz output rate, rounding to the
// nearest frame.
func elapsedFrames(p audio.Position) int {
	return int((p.Elapsed*outRate + time.Second/2) / time.Second)
}

// TestGaplessFLAC covers that two queued FLAC tracks play through the sink with no silent gap
// and that the reported track changes when the second one reaches the device.
func TestGaplessFLAC(t *testing.T) {
	t.Parallel()

	engine := audio.NewEngine(outRate)
	sink := audiotest.NewSink(engine, outRate, readAhead)
	trackA := openTrack(t, "s16-44k-stereo.flac")
	trackB := openTrack(t, "s16-44k-stereo.flac")

	sink.Flush(func() { engine.Load(trackA, 0) })
	engine.Enqueue(trackB)
	sink.Play()

	out := sink.Advance(fixtureFrames - 50)

	pos := engine.Position(sink.Buffered())
	assert.Same(t, trackA, pos.Track)
	assert.Equal(t, fixtureFrames-50, elapsedFrames(pos))

	out = append(out, sink.Advance(100)...)

	pos = engine.Position(sink.Buffered())
	assert.Same(t, trackB, pos.Track, "the track changes when its audio reaches the device")
	assert.Equal(t, 50, elapsedFrames(pos))

	out = append(out, sink.Advance(fixtureFrames)...)

	// A sine has isolated zero samples. Two silent frames in a row would be a gap.
	for i := 1; i < 2*fixtureFrames; i++ {
		silent := out[i] == [2]float64{} && out[i-1] == [2]float64{}
		require.False(t, silent, "gap at frame %d", i)
	}

	assert.Equal(t, [2]float64{}, out[2*fixtureFrames+10], "silence after the queue ends")
	assert.Equal(t, 2, closeFinished(t, engine))
}

// TestResampledPlayback covers that a 96 kHz track played at 44.1 kHz keeps its duration.
func TestResampledPlayback(t *testing.T) {
	t.Parallel()

	engine := audio.NewEngine(outRate)
	sink := audiotest.NewSink(engine, outRate, readAhead)
	track := openTrack(t, "s24-96k-stereo.flac")

	sink.Flush(func() { engine.Load(track, 0) })
	sink.Play()

	out := sink.Advance(fixtureFrames + 1000)

	last := 0

	for i, frame := range out {
		if frame != [2]float64{} {
			last = i
		}
	}

	assert.InDelta(t, fixtureFrames, last, 10, "96 kHz plays for the same duration at 44.1 kHz")
	assert.Equal(t, 1, closeFinished(t, engine))
}

// TestSeekThroughFlush covers that a seek made inside a sink flush moves the heard position at
// once and that playback continues from there.
func TestSeekThroughFlush(t *testing.T) {
	t.Parallel()

	engine := audio.NewEngine(outRate)
	sink := audiotest.NewSink(engine, outRate, readAhead)
	track := openTrack(t, "s16-44k-stereo.flac")

	sink.Flush(func() { engine.Load(track, 0) })
	sink.Play()
	sink.Advance(1000)

	var seekErr error

	sink.Flush(func() { seekErr = engine.Seek(track, 250*time.Millisecond) })
	require.NoError(t, seekErr)

	pos := engine.Position(sink.Buffered())
	assert.Same(t, track, pos.Track)
	assert.Equal(t, 250*time.Millisecond, pos.Elapsed)

	sink.Advance(441)

	pos = engine.Position(sink.Buffered())
	assert.Equal(t, 260*time.Millisecond, pos.Elapsed)

	require.NoError(t, track.Close())
}

// TestRapidSkipsAreRaceFree plays audio on one goroutine while another skips tracks as fast as
// it can. That goroutine also seeks and queues tracks. Run with -race.
func TestRapidSkipsAreRaceFree(t *testing.T) {
	t.Parallel()

	engine := audio.NewEngine(outRate)
	sink := audiotest.NewSink(engine, outRate, readAhead)
	sink.Play()

	stop := make(chan struct{})

	var wg sync.WaitGroup

	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				sink.Advance(256)
			}
		}
	})

	opened := 0
	closed := 0

	for i := range 10 {
		track := openTrack(t, "s16-44k-stereo.flac")
		next := openTrack(t, "vorbis-44k.ogg")
		opened += 2

		sink.Flush(func() { engine.Load(track, 0) })
		engine.Enqueue(next)

		var seekErr error

		sink.Flush(func() { seekErr = engine.Seek(track, time.Duration(i)*10*time.Millisecond) })

		// The track may finish between Enqueue and Seek. Any other error is a bug.
		if seekErr != nil {
			require.ErrorIs(t, seekErr, audio.ErrNotCurrent)
		}

		_ = engine.Position(sink.Buffered())
		closed += closeFinished(t, engine)
	}

	close(stop)
	wg.Wait()

	sink.Flush(func() { engine.Load(nil, 0) })

	closed += closeFinished(t, engine)

	assert.Equal(t, opened, closed, "every opened track is handed back to be closed")
}
