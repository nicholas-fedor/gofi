// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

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
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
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
//
// Parameters:
//   - samples: the frames to fill.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream.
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
//
// Returns:
//   - error: always nil.
func (*seqStream) Err() error { return nil }

// Len returns the stream length in frames.
//
// Returns:
//   - int: the length in frames.
func (s *seqStream) Len() int { return s.frames }

// Position returns the next frame index.
//
// Returns:
//   - int: the frame index.
func (s *seqStream) Position() int { return s.pos }

// Close does nothing.
//
// Returns:
//   - error: always nil.
func (*seqStream) Close() error { return nil }

// Seek moves to a frame.
//
// Parameters:
//   - p: the frame to move to.
//
// Returns:
//   - error: always nil.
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
//   - *engine.Track: the track.
//   - *seqStream: its stream.
func seqTrack(id float64, frames, rate int) (*engine.Track, *seqStream) {
	stream := &seqStream{id: id, frames: frames, pos: 0}
	dec := &decode.Decoded{
		Stream: stream, Format: beep.Format{SampleRate: beep.SampleRate(rate), NumChannels: 2, Precision: 2},
		Frames: frames, Seekable: true,
	}

	return engine.NewTrack(dec, 1), stream
}

// TestFollowingOutputPlays covers the device receiving the frames in order while the output plays.
// It covers silence while the output is paused, with the frames kept, and the ring's frames counted
// as buffered.
func TestFollowingOutputPlays(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		device := output.NewFakeDevice(nil)
		track, _ := seqTrack(1, cdRate, cdRate)
		eng, out := openFollowing(ctx, t, device)

		out.Flush(func() { eng.Load(track, 0) })

		assert.Equal(t, make([]float32, 8), output.Take(device, 4), "a paused output plays silence")

		out.Play()
		synctest.Wait()

		assert.Equal(t, audio.FrameCount(10*time.Millisecond, cdRate), out.Buffered(), "the ring fills")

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
		first, _ := seqTrack(1, 100, cdRate)
		second, _ := seqTrack(2, hiRate, hiRate)
		eng, out := openFollowing(ctx, t, device)

		out.Flush(func() { eng.Load(first, 0) })
		eng.EnqueueAt(second, 0)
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

// TestFollowingOutputRefills covers the ring filling as soon as a rate switch ends, before the device
// reads again:
//   - a switch to the rate of a track, once the device has played what it took.
//   - a switch that a skip to a track at the current rate ends while the ring drains.
func TestFollowingOutputRefills(t *testing.T) {
	t.Parallel()

	t.Run("switched", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			device := output.NewFakeDevice(nil)
			track, _ := seqTrack(1, hiRate, hiRate)
			eng, out := openFollowing(t.Context(), t, device)

			out.Flush(func() { eng.Load(track, 0) })
			out.Play()

			time.Sleep(device.Last().Latency())
			synctest.Wait()

			require.Equal(t, hiRate, out.SampleRate())
			assert.Equal(t, audio.FrameCount(10*time.Millisecond, hiRate), out.Buffered())
		})
	})

	t.Run("skipped", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			device := output.NewFakeDevice(nil)
			first, _ := seqTrack(1, 100, cdRate)
			second, _ := seqTrack(2, hiRate, hiRate)
			third, _ := seqTrack(3, cdRate, cdRate)
			eng, out := openFollowing(t.Context(), t, device)

			out.Flush(func() { eng.Load(first, 0) })
			eng.EnqueueAt(second, 0)
			out.Play()
			synctest.Wait()
			require.Equal(t, hiRate, eng.WantRate(), "the ring drains for the second track")

			out.Flush(func() { eng.Load(third, 0) })
			synctest.Wait()

			assert.Equal(t, 1, device.Streams())
			assert.Equal(t, audio.FrameCount(10*time.Millisecond, cdRate), out.Buffered())
			assert.Equal(t, []float32{0, 3, 1, 3}, output.Take(device, 2))
		})
	})
}

// TestFollowingOutputLostWhileDraining covers a device that fails while it plays out the frames before
// a rate switch. The output reports the failure and opens no other stream.
func TestFollowingOutputLostWhileDraining(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		device := output.NewFakeDevice(nil)
		first, _ := seqTrack(1, 100, cdRate)
		second, _ := seqTrack(2, hiRate, hiRate)
		eng, out := openFollowing(t.Context(), t, device)

		out.Flush(func() { eng.Load(first, 0) })
		eng.EnqueueAt(second, 0)
		out.Play()
		synctest.Wait()
		require.Equal(t, hiRate, eng.WantRate(), "the ring drains for the second track")
		require.Positive(t, out.Buffered())

		device.Last().Fail(output.ErrLost)
		time.Sleep(time.Second)
		synctest.Wait()

		require.ErrorIs(t, out.Err(), output.ErrDevice)
		require.ErrorIs(t, out.Err(), output.ErrLost)
		assert.Equal(t, 1, device.Streams())
	})
}

// TestFollowingOutputRefusedRate covers a device that refuses the rate a track requests. The
// output reopens at the old rate, and the track plays resampled to it.
func TestFollowingOutputRefusedRate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		device := output.NewFakeDevice(map[int]bool{hiRate: true})
		track, _ := seqTrack(1, hiRate, hiRate)
		eng, out := openFollowing(ctx, t, device)

		out.Flush(func() { eng.Load(track, 0) })
		out.Play()

		time.Sleep(time.Second)
		synctest.Wait()

		require.Equal(t, 2, device.Streams())
		assert.Equal(t, cdRate, device.Last().Rate())
		assert.Equal(t, cdRate, out.SampleRate())
		assert.Zero(t, eng.WantRate())
		require.NoError(t, out.Err())
	})
}

// TestFollowingOutputFlushAndFailure covers:
//   - a flush that empties the ring.
//   - a device that fails, which the output reports as a device failure.
//   - the end of the output's lifetime, which closes the stream and the connection.
func TestFollowingOutputFlushAndFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())

		device := output.NewFakeDevice(nil)
		track, _ := seqTrack(1, cdRate, cdRate)
		eng, out := openFollowing(ctx, t, device)

		out.Flush(func() { eng.Load(track, 0) })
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

// TestNullOutputFollowsRates covers a source that follows its tracks' rates. The null sink switches
// to the rate a track requests. The track then plays, and the clock pulls at that rate.
func TestNullOutputFollowsRates(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		track, _ := seqTrack(1, 192_000*2, 192_000)

		eng, out, err := engine.Open(ctx, engine.OpenOptions{
			AppName: "", SampleRate: 0, Output: engine.OutputOf(output.OpenNull),
		})
		require.NoError(t, err)

		out.Flush(func() { eng.Load(track, 0) })
		out.Play()

		time.Sleep(time.Second)
		synctest.Wait()

		assert.Equal(t, 192_000, out.SampleRate())
		assert.Equal(t, 192_000, out.Device().SampleRate)
		assert.Zero(t, eng.WantRate())

		pos := eng.Position(0)
		assert.Same(t, track, pos.Track)
		assert.InDelta(t, time.Second.Seconds(), pos.Elapsed.Seconds(), 0.05, "a second of the track at its rate")
	})
}

// openFollowing opens an engine in auto that plays into a following output on device.
//
// Parameters:
//   - ctx: the output's lifetime.
//   - t: the test.
//   - device: the fake device.
//
// Returns:
//   - *engine.Engine: the engine, which follows the tracks' rates.
//   - *output.Following: the output, at the default rate.
func openFollowing(ctx context.Context, t *testing.T, device *output.FakeDevice) (*engine.Engine, *output.Following) {
	t.Helper()

	var out *output.Following

	opener := func(ctx context.Context, opts output.Options, src output.FrameSource) (output.DeviceSink, error) {
		out = output.OpenFake(ctx, t, device, src, opts.SampleRate)

		return out, nil
	}

	eng, _, err := engine.Open(ctx, engine.OpenOptions{AppName: "", SampleRate: 0, Output: opener})
	require.NoError(t, err)

	return eng, out
}
