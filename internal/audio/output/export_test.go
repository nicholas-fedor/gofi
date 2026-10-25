// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"context"
	"sync"
	"testing"
	"time"
)

// The fakes and helpers the integration tests drive the outputs with.
type (
	// FakeDevice opens fake device streams, as the integration tests drive them.
	FakeDevice = fakeDevice
	// FakeStream is a fake device stream.
	FakeStream = fakeStream
)

// The values the integration tests compare with.
const (
	// SampleFormat is the sample format the outputs report.
	SampleFormat = sampleFormat
)

// ErrLost is the failure of a fake device that is lost.
var ErrLost = errLost

// NewFakeDevice returns a fake device that refuses the rates in refuse.
//
// Parameters:
//   - refuse: the rates to refuse, or nil.
//
// Returns:
//   - *FakeDevice: the device.
func NewFakeDevice(refuse map[int]bool) *FakeDevice {
	return &fakeDevice{refuse: refuse, streams: nil, mu: sync.Mutex{}, released: false}
}

// OpenFake opens a following output on a fake device, as openFake does.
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
func OpenFake(ctx context.Context, t *testing.T, device *FakeDevice, src FrameSource, rate int) *Following {
	t.Helper()

	return openFake(ctx, t, device, src, rate)
}

// Take has the device take frames from the output's current stream, as take does.
//
// Parameters:
//   - device: the fake device.
//   - frames: how many frames.
//
// Returns:
//   - []float32: the samples, two a frame.
func Take(device *FakeDevice, frames int) []float32 {
	return take(device, frames)
}

// FramesAt returns how many frames last a length at a rate, as framesIn does.
//
// Parameters:
//   - length: the length.
//   - rate: the rate.
//
// Returns:
//   - int: the frames.
func FramesAt(length time.Duration, rate int) int {
	return framesIn(length, rate)
}

// Last returns the stream the device opened last.
//
// Returns:
//   - *FakeStream: the stream.
func (d *fakeDevice) Last() *FakeStream {
	return d.last()
}

// Streams returns how many streams the device opened.
//
// Returns:
//   - int: the streams.
func (d *fakeDevice) Streams() int {
	d.mu.Lock()
	defer d.mu.Unlock()

	return len(d.streams)
}

// Released reports whether the device's connection closed.
//
// Returns:
//   - bool: whether it closed.
func (d *fakeDevice) Released() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.released
}

// Fail fails the stream, as the device would.
//
// Parameters:
//   - err: the failure.
func (s *fakeStream) Fail(err error) {
	s.fail(err)
}

// State reports whether the stream stopped and whether it closed.
//
// Returns:
//   - bool: whether it stopped.
//   - bool: whether it closed.
//

func (s *fakeStream) State() (stopped, closed bool) {
	return s.state()
}
