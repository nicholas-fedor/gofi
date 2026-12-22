// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine_test

import (
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
)

// remoteBody reads a file as a server's response does, without seeking.
type remoteBody struct {
	io.ReadCloser
}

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
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - *engine.Track: the track.
func openTrack(t *testing.T, name string) *engine.Track {
	t.Helper()

	f, err := os.Open(filepath.Join("..", "testdata", name))
	require.NoError(t, err)

	dec, err := decode.Decode(t.Context(), f, audio.CodecForName(name))
	require.NoError(t, err)

	return engine.NewTrack(dec, 1)
}

// openRemote decodes the named testdata file as a remote track, which cannot seek and decodes ahead
// of the audio thread, failing the test on error.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - *engine.Track: the track.
func openRemote(t *testing.T, name string) *engine.Track {
	t.Helper()

	f, err := os.Open(filepath.Join("..", "testdata", name))
	require.NoError(t, err)

	body := remoteBody{ReadCloser: f}

	dec, err := decode.Decode(t.Context(), body, audio.CodecForName(name))
	require.NoError(t, err)

	buffered, err := decode.NewBuffered(t.Context(), decode.Feed{Decoded: dec, Stop: body})
	require.NoError(t, err)

	return engine.NewTrack(buffered, 1)
}

// closeFinished closes every track the engine has finished and returns how many it closed.
//
// Parameters:
//   - t: the test.
//   - eng: the engine.
//
// Returns:
//   - int: the count.
func closeFinished(t *testing.T, eng *engine.Engine) int {
	t.Helper()

	done := eng.TakeFinished()
	for _, f := range done {
		require.NoError(t, f.Track.Close())
	}

	return len(done)
}

// elapsedFrames converts a position to frames at the 44.1 kHz output rate, rounding to the nearest
// frame.
//
// Parameters:
//   - p: the position.
//
// Returns:
//   - int: the frame count.
func elapsedFrames(p engine.Position) int {
	return int((p.Elapsed*outRate + time.Second/2) / time.Second)
}

// TestGaplessFLAC covers that two queued FLAC tracks play through the sink with no silent gap
// and that the reported track changes when the device starts to play the second one.
func TestGaplessFLAC(t *testing.T) {
	t.Parallel()

	eng, sink := audiotest.OpenEngine(t, outRate, readAhead)
	trackA := openTrack(t, "s16-44k-stereo.flac")
	trackB := openTrack(t, "s16-44k-stereo.flac")

	sink.Flush(func() { eng.Load(trackA, 0) })
	eng.EnqueueAt(trackB, 0)
	sink.Play()

	out := sink.Advance(fixtureFrames - 50)

	pos := eng.Position(sink.Buffered())
	assert.Same(t, trackA, pos.Track)
	assert.Equal(t, fixtureFrames-50, elapsedFrames(pos))

	out = append(out, sink.Advance(100)...)

	pos = eng.Position(sink.Buffered())
	assert.Same(t, trackB, pos.Track, "the track changes when its audio reaches the device")
	assert.Equal(t, 50, elapsedFrames(pos))

	out = append(out, sink.Advance(fixtureFrames)...)

	// A sine has isolated zero samples. A gap would be two silent frames in a row.
	for i := 1; i < 2*fixtureFrames; i++ {
		silent := out[i] == [2]float64{} && out[i-1] == [2]float64{}
		require.False(t, silent, "gap at frame %d", i)
	}

	assert.Equal(t, [2]float64{}, out[2*fixtureFrames+10], "silence after the queue ends")
	assert.Equal(t, 2, closeFinished(t, eng))
}

// TestResampledPlayback covers that a 96 kHz track played at 44.1 kHz keeps its duration.
func TestResampledPlayback(t *testing.T) {
	t.Parallel()

	eng, sink := audiotest.OpenEngine(t, outRate, readAhead)
	track := openTrack(t, "s24-96k-stereo.flac")

	sink.Flush(func() { eng.Load(track, 0) })
	sink.Play()

	out := sink.Advance(fixtureFrames + 1000)

	last := 0

	for i, frame := range out {
		if frame != [2]float64{} {
			last = i
		}
	}

	assert.InDelta(t, fixtureFrames, last, 10, "96 kHz plays for the same duration at 44.1 kHz")
	assert.Equal(t, 1, closeFinished(t, eng))
}

// TestSeekThroughFlush covers that a seek made inside a sink flush moves the heard position at
// once and that playback continues from there.
func TestSeekThroughFlush(t *testing.T) {
	t.Parallel()

	eng, sink := audiotest.OpenEngine(t, outRate, readAhead)
	track := openTrack(t, "s16-44k-stereo.flac")

	sink.Flush(func() { eng.Load(track, 0) })
	sink.Play()
	sink.Advance(1000)

	var seekErr error

	sink.Flush(func() { seekErr = eng.Seek(track, 250*time.Millisecond) })
	require.NoError(t, seekErr)

	pos := eng.Position(sink.Buffered())
	assert.Same(t, track, pos.Track)
	assert.Equal(t, 250*time.Millisecond, pos.Elapsed)

	sink.Advance(441)

	pos = eng.Position(sink.Buffered())
	assert.Equal(t, 260*time.Millisecond, pos.Elapsed)

	require.NoError(t, track.Close())
}

// TestRapidSkipsAreRaceFree plays audio on one goroutine while another skips, seeks, and queues
// tracks as fast as it can. Run with -race.
func TestRapidSkipsAreRaceFree(t *testing.T) {
	t.Parallel()

	eng, sink := audiotest.OpenEngine(t, outRate, readAhead)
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

		sink.Flush(func() { eng.Load(track, 0) })
		eng.EnqueueAt(next, 0)

		var seekErr error

		sink.Flush(func() { seekErr = eng.Seek(track, time.Duration(i)*10*time.Millisecond) })

		// The track may finish between Enqueue and Seek, and any other error is a bug.
		if seekErr != nil {
			require.ErrorIs(t, seekErr, engine.ErrNotCurrent)
		}

		_ = eng.Position(sink.Buffered())
		closed += closeFinished(t, eng)
	}

	close(stop)
	wg.Wait()

	sink.Flush(func() { eng.Load(nil, 0) })

	closed += closeFinished(t, eng)

	assert.Equal(t, opened, closed, "every opened track is handed back to be closed")
}

// TestGaplessRemote covers two remote tracks played back to back through their decode-ahead
// buffers. They play exactly the frames the local files play, with no fade at either start and no
// silence between them, and the position follows the device as it does for local files.
func TestGaplessRemote(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		play := func(open func(*testing.T, string) *engine.Track) [][2]float64 {
			eng, sink := audiotest.OpenEngine(t, outRate, readAhead)
			trackA := open(t, "s16-44k-stereo.flac")
			trackB := open(t, "vorbis-44k.ogg")

			// The whole of each track fits in its buffer, so each has decoded to its end.
			synctest.Wait()

			sink.Flush(func() { eng.Load(trackA, 0) })
			eng.EnqueueAt(trackB, 0)
			sink.Play()

			out := sink.Advance(fixtureFrames + 50)

			pos := eng.Position(sink.Buffered())
			assert.Same(t, trackB, pos.Track)
			assert.Equal(t, 50, elapsedFrames(pos))

			out = append(out, sink.Advance(fixtureFrames)...)

			assert.Equal(t, 2, closeFinished(t, eng))

			return out
		}

		assert.Equal(t, play(openTrack), play(openRemote), "remote tracks play the frames local files play")
	})
}

// TestRapidRemoteSwapsAreRaceFree plays remote tracks on one goroutine while another loads them,
// queues them, and swaps them. Run with -race.
func TestRapidRemoteSwapsAreRaceFree(t *testing.T) {
	t.Parallel()

	eng, sink := audiotest.OpenEngine(t, outRate, readAhead)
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
		track := openRemote(t, "s16-44k-stereo.flac")
		next := openRemote(t, "vorbis-44k.ogg")
		reopened := openRemote(t, "s16-44k-stereo.flac")
		opened += 3

		sink.Flush(func() { eng.Load(track, 0) })
		eng.EnqueueAt(next, 0)

		var swapErr error

		sink.Flush(func() { swapErr = eng.Swap(track, reopened, time.Duration(i)*10*time.Millisecond) })

		// The track may finish before the swap, which then refuses, and any other error is a bug.
		if swapErr != nil {
			require.ErrorIs(t, swapErr, engine.ErrNotCurrent)
			require.NoError(t, reopened.Close())

			closed++
		}

		_ = eng.Position(sink.Buffered())
		closed += closeFinished(t, eng)
	}

	close(stop)
	wg.Wait()

	sink.Flush(func() { eng.Load(nil, 0) })

	closed += closeFinished(t, eng)

	assert.Equal(t, opened, closed, "every opened track is handed back to be closed")
}
