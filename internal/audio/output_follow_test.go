// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeStream is a device stream that the test drives as the device would.
type fakeStream struct {
	// err is the device's failure, or nil.
	err error
	// fill asks the output for frames.
	fill func(samples []float32)
	// rate is the stream's rate.
	rate int
	// mu guards err, stopped and closed, which the test and the output's pump share.
	mu sync.Mutex
	// stopped reports whether the stream stopped asking for frames.
	stopped bool
	// closed reports whether the stream closed.
	closed bool
}

// fakeDevice opens fake streams, refusing the rates it is told to.
type fakeDevice struct {
	// refuse holds the rates the device refuses.
	refuse map[int]bool
	// streams are the streams opened, in order.
	streams []*fakeStream
	// mu guards the fields.
	mu sync.Mutex
	// released reports whether the connection closed.
	released bool
}

// errRefused is the failure of a device that refuses a rate.
var errRefused = errors.New("rate refused")

// errLost is the failure of a device that went away.
var errLost = errors.New("device lost")

// Close closes the stream.
func (s *fakeStream) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true
}

// Err returns the device's failure.
//
// Returns:
//   - error: the failure, or nil.
func (s *fakeStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.err
}

// fail makes the device fail.
//
// Parameters:
//   - err: the failure.
func (s *fakeStream) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.err = err
}

// state returns whether the stream stopped and closed.
//
// Returns:
//   - bool: whether it stopped.
//   - bool: whether it closed.
func (s *fakeStream) state() (stopped, closed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.stopped, s.closed
}

// Latency returns a tenth of a second.
//
// Returns:
//   - [time.Duration]: the latency.
func (*fakeStream) Latency() time.Duration { return 100 * time.Millisecond }

// Rate returns the stream's rate.
//
// Returns:
//   - int: the rate.
func (s *fakeStream) Rate() int { return s.rate }

// Stop stops the stream.
func (s *fakeStream) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.stopped = true
}

// open opens a fake stream at rate, unless the device refuses it.
//
// Parameters:
//   - rate: the rate.
//   - fill: the output's callback.
//
// Returns:
//   - deviceStream: the stream.
//   - error: errRefused for a refused rate.
func (d *fakeDevice) open(rate int, fill func(samples []float32)) (deviceStream, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.refuse[rate] {
		return nil, errRefused
	}

	stream := &fakeStream{err: nil, fill: fill, rate: rate, mu: sync.Mutex{}, stopped: false, closed: false}
	d.streams = append(d.streams, stream)

	return stream, nil
}

// last returns the stream opened last.
//
// Returns:
//   - *fakeStream: the stream.
func (d *fakeDevice) last() *fakeStream {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.streams[len(d.streams)-1]
}

// release records that the connection closed.
func (d *fakeDevice) release() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.released = true
}

// openFake opens a following output on a fake device at rate, playing from src.
//
// Parameters:
//   - ctx: the output's lifetime.
//   - t: the test.
//   - device: the fake device.
//   - src: the frame source.
//   - rate: the first rate.
//
// Returns:
//   - *FollowingOutput: the output.
func openFake(ctx context.Context, t *testing.T, device *fakeDevice, src FrameSource, rate int) *FollowingOutput {
	t.Helper()

	opts := Options{AppName: "gofi", SampleRate: rate, DeviceBuffer: 0, StreamBuffer: 10 * time.Millisecond}

	out, err := newFollowingOutput(ctx, &opts, src, device.open, "fake", device.release)
	require.NoError(t, err)

	return out
}

// take has the device take frames from the output's current stream.
//
// Parameters:
//   - device: the fake device.
//   - frames: how many frames.
//
// Returns:
//   - []float32: the samples, two a frame.
func take(device *fakeDevice, frames int) []float32 {
	samples := make([]float32, channels*frames)
	device.last().fill(samples)

	return samples
}

// TestFollowingOutputPlays covers the frames reaching the device in order while the output
// plays, silence while it is paused with the frames kept, and the ring's frames counted as
// buffered.
func TestFollowingOutputPlays(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		device := &fakeDevice{refuse: nil, streams: nil, mu: sync.Mutex{}, released: false}
		engine := NewFollowingEngine(cdRate)
		track, _ := seqTrack(1, cdRate, cdRate)
		out := openFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(track, 0) })

		assert.Equal(t, make([]float32, 8), take(device, 4), "a paused output plays silence")

		out.Play()
		synctest.Wait()

		assert.Equal(t, framesIn(10*time.Millisecond, cdRate), out.Buffered(), "the ring fills")

		samples := take(device, 3)
		assert.Equal(t, []float32{0, 1, 1, 1, 2, 1}, samples)

		out.Pause()
		assert.Equal(t, make([]float32, 4), take(device, 2))

		out.Play()
		assert.Equal(t, []float32{3, 1}, take(device, 1), "the frames kept play on")

		assert.Equal(t, Device{Backend: "fake", Format: sampleFormat, SampleRate: cdRate}, out.Device())
	})
}

// TestFollowingOutputSwitchesRate covers a track at another rate after the current one: the
// device plays the first track out, the old stream stops and closes, and the next track plays
// through a stream at its own rate.
func TestFollowingOutputSwitchesRate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		device := &fakeDevice{refuse: nil, streams: nil, mu: sync.Mutex{}, released: false}
		engine := NewFollowingEngine(cdRate)
		first, _ := seqTrack(1, 100, cdRate)
		second, _ := seqTrack(2, hiRate, hiRate)
		out := openFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(first, 0) })
		engine.Enqueue(second)
		out.Play()

		old := device.last()

		for range 20 {
			take(device, 100)
			synctest.Wait()
		}

		time.Sleep(time.Second)
		synctest.Wait()

		require.Len(t, device.streams, 2)

		stopped, closed := old.state()
		assert.True(t, stopped)
		assert.True(t, closed)
		assert.Equal(t, hiRate, out.SampleRate())
		assert.Equal(t, hiRate, engine.Rate())

		samples := take(device, 2)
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

		device := &fakeDevice{refuse: map[int]bool{hiRate: true}, streams: nil, mu: sync.Mutex{}, released: false}
		engine := NewFollowingEngine(cdRate)
		track, _ := seqTrack(1, hiRate, hiRate)
		out := openFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(track, 0) })
		out.Play()

		time.Sleep(time.Second)
		synctest.Wait()

		require.Len(t, device.streams, 2)
		assert.Equal(t, cdRate, device.last().rate)
		assert.Equal(t, cdRate, out.SampleRate())
		assert.Zero(t, engine.WantRate())
		require.NoError(t, out.Err())
	})
}

// TestFollowingOutputFlushAndFailure covers a flush, which empties the ring, a device that fails, which the output reports as a device failure, and the end
// of the output's lifetime, which closes the stream and the connection.
func TestFollowingOutputFlushAndFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())

		device := &fakeDevice{refuse: nil, streams: nil, mu: sync.Mutex{}, released: false}
		engine := NewFollowingEngine(cdRate)
		track, _ := seqTrack(1, cdRate, cdRate)
		out := openFake(ctx, t, device, engine, cdRate)

		out.Flush(func() { engine.Load(track, 0) })
		out.Play()
		synctest.Wait()
		require.Positive(t, out.Buffered())

		ran := false

		out.Pause()
		out.Flush(func() { ran = true })
		assert.True(t, ran)
		assert.Zero(t, out.Buffered())

		device.last().fail(errLost)
		time.Sleep(time.Second)
		synctest.Wait()
		require.ErrorIs(t, out.Err(), ErrDevice)
		require.ErrorIs(t, out.Err(), errLost)

		cancel()
		synctest.Wait()

		_, closed := device.last().state()
		assert.True(t, closed)

		device.mu.Lock()
		defer device.mu.Unlock()

		assert.True(t, device.released)
	})
}

// TestFollowingOutputVolume covers the gain the device ramps to: a change of volume moves a
// little each frame and ends at the new gain, and a gain that is not a positive number mutes.
func TestFollowingOutputVolume(t *testing.T) {
	t.Parallel()

	samples := []float32{1, 1, 1, 1, 1, 1, 1, 1}
	end := rampGain(samples, 1, 0.5)
	assert.InDelta(t, 0.5, end, 0)
	assert.InDeltaSlice(t, []float32{0.875, 0.875, 0.75, 0.75, 0.625, 0.625, 0.5, 0.5}, samples, 1e-6)

	synctest.Test(t, func(t *testing.T) {
		device := &fakeDevice{refuse: nil, streams: nil, mu: sync.Mutex{}, released: false}
		out := openFake(t.Context(), t, device, &frameSilence{}, cdRate)

		for _, volume := range []float64{math.NaN(), -1, math.Inf(1)} {
			out.SetVolume(volume)
			assert.Zero(t, math.Float64frombits(out.volume.Load()), "%v", volume)
		}
	})
}

// frameSilence is a frame source of silence.
type frameSilence struct{}

// Stream fills dst with silence.
//
// Parameters:
//   - dst: where the frames go.
func (*frameSilence) Stream(dst [][2]float64) { clear(dst) }
