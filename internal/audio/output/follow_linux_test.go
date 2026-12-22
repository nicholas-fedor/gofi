// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package output

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cdRate is the rate the outputs open at.
const cdRate = 44_100

// fakeStream is a device stream that the test drives as the device would.
type fakeStream struct {
	// err is the device's failure, or nil.
	err error
	// fill asks the output for frames.
	fill func(samples []float32)
	// rate is the stream's rate.
	rate int
	// checks is how many times the output's pump asked for the failure, once each time it woke.
	checks int
	// mu guards err, checks, stopped, and closed, which the test and the output's pump share.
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

// errLost is the failure of a device that is lost.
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

	s.checks++

	return s.err
}

// checked returns how many times the output's pump asked for the failure.
//
// Returns:
//   - int: the times.
func (s *fakeStream) checked() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.checks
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
//   - stopped: whether it stopped.
//   - closed: whether it closed.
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
//   - error: the failure of a device that refuses the rate.
func (d *fakeDevice) open(rate int, fill func(samples []float32)) (deviceStream, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.refuse[rate] {
		return nil, errRefused
	}

	stream := &fakeStream{err: nil, fill: fill, rate: rate, checks: 0, mu: sync.Mutex{}, stopped: false, closed: false}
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

// openFake opens a following output that plays a frame source on a fake device at a rate.
//
// Parameters:
//   - ctx: the output's lifetime.
//   - t: the test.
//   - device: the fake device.
//   - src: the frame source.
//   - rate: the first rate.
//
// Returns:
//   - *Following: the output.
func openFake(ctx context.Context, t *testing.T, device *fakeDevice, src FrameSource, rate int) *Following {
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

// frameSilence is a frame source of silence.
type frameSilence struct{}

// Stream fills the frames with silence.
//
// Parameters:
//   - dst: where the frames go.
func (*frameSilence) Stream(dst [][2]float64) { clear(dst) }

// TestFollowingOutputIdle covers a paused output, whose pump wakes no more than five times a second
// and still notices a device that fails.
func TestFollowingOutputIdle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		device := &fakeDevice{refuse: nil, streams: nil, mu: sync.Mutex{}, released: false}
		out := openFake(t.Context(), t, device, &frameSilence{}, cdRate)

		time.Sleep(10 * time.Second)
		synctest.Wait()
		assert.LessOrEqual(t, device.last().checked(), 50)

		device.last().fail(errLost)
		time.Sleep(time.Second)
		synctest.Wait()
		require.ErrorIs(t, out.Err(), errLost)
	})
}
