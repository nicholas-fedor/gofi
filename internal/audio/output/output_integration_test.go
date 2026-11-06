// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output_test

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
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// The rates the tests play at.
const (
	// cdRate is the rate the outputs open at.
	cdRate = 44_100
	// hiRate is a track's higher rate.
	hiRate = 96_000
)

// seqStream yields frames whose left channel is the frame index and right channel is the id.
type seqStream struct {
	// id is the right channel's value.
	id float64
	// frames is the stream's length.
	frames int
	// pos is the next frame.
	pos int
}

// Stream writes the next frames, and stops at the end.
func (s *seqStream) Stream(samples [][2]float64) (int, bool) {
	if s.pos >= s.frames {
		return 0, false
	}

	n := min(len(samples), s.frames-s.pos)
	for i := range n {
		samples[i] = [2]float64{float64(s.pos + i), s.id}
	}

	s.pos += n

	return n, true
}

// Err returns nil.
func (*seqStream) Err() error { return nil }

// Len returns the stream length in frames.
func (s *seqStream) Len() int { return s.frames }

// Position returns the next frame index.
func (s *seqStream) Position() int { return s.pos }

// Close does nothing.
func (*seqStream) Close() error { return nil }

// Seek moves to a frame.
func (s *seqStream) Seek(p int) error {
	s.pos = p

	return nil
}

// seqTrack returns a seekable track of a sequence of frames at a rate.
//
// Parameters:
//   - id: the right channel's value.
//   - frames: the track's length.
//   - rate: its rate.
//
// Returns:
//   - *audio.Track: the track.
//   - *seqStream: its stream.
func seqTrack(id float64, frames, rate int) (*audio.Track, *seqStream) {
	stream := &seqStream{id: id, frames: frames, pos: 0}
	dec := &decode.Decoded{
		Stream: stream, Format: beep.Format{SampleRate: beep.SampleRate(rate), NumChannels: 2, Precision: 2},
		Frames: frames, Seekable: true,
	}

	return audio.NewTrack(dec, 1), stream
}

// TestFollowingOutputPlays covers the frames reaching the device in order while the output
// plays. It covers silence while the output is paused, with the frames kept. It also covers the
// ring's frames counted as buffered.
func TestFollowingOutputPlays(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		device := output.NewFakeDevice(nil)
		engine := audio.NewFollowingEngine(cdRate)
		track, _ := seqTrack(1, cdRate, cdRate)
		out := output.OpenFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(track, 0) })

		assert.Equal(t, make([]float32, 8), output.Take(device, 4), "a paused output plays silence")

		out.Play()
		synctest.Wait()

		assert.Equal(t, media.FrameCount(10*time.Millisecond, cdRate), out.Buffered(), "the ring fills")

		samples := output.Take(device, 3)
		assert.Equal(t, []float32{0, 1, 1, 1, 2, 1}, samples)

		out.Pause()
		assert.Equal(t, make([]float32, 4), output.Take(device, 2))

		out.Play()
		assert.Equal(t, []float32{3, 1}, output.Take(device, 1), "the frames kept play on")

		assert.Equal(t, output.Device{Backend: "fake", Format: output.SampleFormat, SampleRate: cdRate}, out.Device())
	})
}

// TestFollowingOutputSwitchesRate covers a track at another rate after the current one. The
// device plays the first track out, and the old stream stops and closes. The next track plays
// through a stream at its own rate.
func TestFollowingOutputSwitchesRate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		device := output.NewFakeDevice(nil)
		engine := audio.NewFollowingEngine(cdRate)
		first, _ := seqTrack(1, 100, cdRate)
		second, _ := seqTrack(2, hiRate, hiRate)
		out := output.OpenFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(first, 0) })
		engine.Enqueue(second)
		out.Play()

		old := device.Last()

		for range 20 {
			output.Take(device, 100)
			synctest.Wait()
		}

		time.Sleep(time.Second)
		synctest.Wait()

		require.Equal(t, 2, device.Streams())

		stopped, closed := old.State()
		assert.True(t, stopped)
		assert.True(t, closed)
		assert.Equal(t, hiRate, out.SampleRate())

		samples := output.Take(device, 2)
		assert.Equal(t, []float32{0, 2, 1, 2}, samples, "the second track plays from its start")
	})
}

// TestFollowingOutputRefusedRate covers a device that refuses the rate a track asks for: the
// output reopens at the old rate, and the track plays resampled to it.
func TestFollowingOutputRefusedRate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		device := output.NewFakeDevice(map[int]bool{hiRate: true})
		engine := audio.NewFollowingEngine(cdRate)
		track, _ := seqTrack(1, hiRate, hiRate)
		out := output.OpenFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(track, 0) })
		out.Play()

		time.Sleep(time.Second)
		synctest.Wait()

		require.Equal(t, 2, device.Streams())
		assert.Equal(t, cdRate, device.Last().Rate())
		assert.Equal(t, cdRate, out.SampleRate())
		assert.Zero(t, engine.WantRate())
		require.NoError(t, out.Err())
	})
}

// TestFollowingOutputFlushAndFailure covers:
//   - a flush, which empties the ring.
//   - a device that fails, which the output reports as a device failure.
//   - the end of the output's lifetime, which closes the stream and the connection.
func TestFollowingOutputFlushAndFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())

		device := output.NewFakeDevice(nil)
		engine := audio.NewFollowingEngine(cdRate)
		track, _ := seqTrack(1, cdRate, cdRate)
		out := output.OpenFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(track, 0) })
		out.Play()
		synctest.Wait()
		require.Positive(t, out.Buffered())

		ran := false

		out.Pause()
		out.Flush(func() { ran = true })
		assert.True(t, ran)
		assert.Zero(t, out.Buffered())

		device.Last().Fail(output.ErrLost)
		time.Sleep(time.Second)
		synctest.Wait()
		require.ErrorIs(t, out.Err(), output.ErrDevice)
		require.ErrorIs(t, out.Err(), output.ErrLost)

		cancel()
		synctest.Wait()

		_, closed := device.Last().State()
		assert.True(t, closed)

		assert.True(t, device.Released())
	})
}

// TestNullOutputFollowsRates covers a source that follows its tracks' rates. The null sink
// switches to the rate a track asks for. The track then plays, and the clock pulls at that rate.
func TestNullOutputFollowsRates(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		engine := audio.NewFollowingEngine(output.DefaultSampleRate)
		track, _ := seqTrack(1, 192_000*2, 192_000)

		out, err := output.OpenNull(ctx, output.Options{AppName: "", SampleRate: output.DefaultSampleRate, DeviceBuffer: 0, StreamBuffer: 0},
			engine)
		require.NoError(t, err)

		out.Flush(func() { engine.Load(track, 0) })
		out.Play()

		time.Sleep(time.Second)
		synctest.Wait()

		assert.Equal(t, 192_000, out.SampleRate())
		assert.Equal(t, 192_000, out.Device().SampleRate)
		assert.Zero(t, engine.WantRate())

		pos := engine.Position(0)
		assert.Same(t, track, pos.Track)
		assert.InDelta(t, time.Second.Seconds(), pos.Elapsed.Seconds(), 0.05, "a second of the track at its rate")
	})
}
