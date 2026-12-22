// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audiotest

import (
	"context"
	"sync"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// Sink is a fake [output.Sink] driven by the test instead of a device clock.
//
// Like a real device stream it reads ahead of playback. Every Advance first tops up a read-ahead
// buffer of a fixed number of frames from the source, then plays frames out of that buffer. This
// makes the values Buffered reports realistic for position math.
type Sink struct {
	src     output.FrameSource
	err     error
	buf     [][2]float64
	scratch [][2]float64
	rate    int
	ahead   int
	volume  float64
	mu      sync.Mutex
	playing bool
}

// testBackend names the fake sink's device.
const testBackend = "audiotest"

var _ output.DeviceSink = (*Sink)(nil)

// NewSink returns a paused fake sink.
//
// Parameters:
//   - src: the frame source to pull from.
//   - rate: the reported output sample rate.
//   - ahead: how many frames the sink reads ahead of playback.
//
// Returns:
//   - *Sink: the fake sink.
func NewSink(src output.FrameSource, rate, ahead int) *Sink {
	return &Sink{
		src:     src,
		err:     nil,
		buf:     nil,
		scratch: nil,
		rate:    rate,
		ahead:   ahead,
		volume:  1,
		mu:      sync.Mutex{},
		playing: false,
	}
}

// OpenEngine opens an engine at rate that plays into a paused fake sink.
//
// Parameters:
//   - t: the test.
//   - rate: the output sample rate the engine plays at.
//   - ahead: how many frames the sink reads ahead of playback.
//
// Returns:
//   - *engine.Engine: the engine.
//   - *Sink: the sink it plays into.
func OpenEngine(t *testing.T, rate, ahead int) (*engine.Engine, *Sink) {
	t.Helper()

	sink := NewSink(nil, rate, ahead)

	opts := engine.OpenOptions{AppName: testBackend, SampleRate: rate, Output: engine.OutputOf(sink.open)}

	eng, _, err := engine.Open(t.Context(), opts)
	if err != nil {
		t.Fatalf("open the engine: %v", err)
	}

	return eng, sink
}

// Advance plays count frames and returns them with the volume applied. A paused sink plays nothing
// and returns nil.
//
// Parameters:
//   - count: how many frames to play.
//
// Returns:
//   - [][2]float64: the frames, or nil while paused.
func (s *Sink) Advance(count int) [][2]float64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.playing {
		return nil
	}

	out := make([][2]float64, 0, count)

	for len(out) < count {
		s.fill()

		take := min(count-len(out), len(s.buf))
		for _, frame := range s.buf[:take] {
			out = append(out, [2]float64{frame[0] * s.volume, frame[1] * s.volume})
		}

		s.buf = s.buf[take:]
	}

	s.fill()

	return out
}

// Buffered returns the frames read ahead but not yet played.
//
// Returns:
//   - int: the number of frames.
func (s *Sink) Buffered() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.buf)
}

// Device returns what the fake sink plays through, a device named "audiotest" that is sent float32
// samples at the output sample rate.
//
// Returns:
//   - output.Device: the device.
func (s *Sink) Device() output.Device {
	return output.Device{Backend: testBackend, Format: "float32", SampleRate: s.SampleRate()}
}

// Err returns the error set by SetErr.
//
// Returns:
//   - error: the error, or nil.
func (s *Sink) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.err
}

// Flush drops the read-ahead buffer and runs the function it is passed.
//
// Parameters:
//   - fn: the function to run while nothing is read.
func (s *Sink) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.buf = s.buf[:0]

	fn()
}

// Pause stops output and keeps the read-ahead buffer.
func (s *Sink) Pause() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.playing = false
}

// Play starts output.
func (s *Sink) Play() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.playing = true
}

// Playing reports whether the sink is playing.
//
// Returns:
//   - bool: whether it is playing.
func (s *Sink) Playing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.playing
}

// SampleRate returns the output sample rate.
//
// Returns:
//   - int: the rate in Hz.
func (s *Sink) SampleRate() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.rate
}

// SetErr makes Err report err, simulating a device failure.
//
// Parameters:
//   - err: the failure, or nil for none.
func (s *Sink) SetErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.err = err
}

// SetSampleRate changes the output sample rate.
//
// Parameters:
//   - rate: the new rate in frames per second.
func (s *Sink) SetSampleRate(rate int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.rate = rate
}

// SetVolume sets the gain applied by Advance.
//
// Parameters:
//   - volume: the gain from 0 to 1.
func (s *Sink) SetVolume(volume float64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.volume = volume
}

// Volume returns the current gain.
//
// Returns:
//   - float64: the gain from 0 to 1.
func (s *Sink) Volume() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.volume
}

// fill tops up the read-ahead buffer from the source.
func (s *Sink) fill() {
	missing := s.ahead - len(s.buf)
	if missing <= 0 {
		return
	}

	if cap(s.scratch) < missing {
		s.scratch = make([][2]float64, 0, missing)[:missing]
	}

	frames := s.scratch[:missing]
	s.src.Stream(frames)

	s.buf = append(s.buf, frames...)
}

// open hands the sink the source it pulls from.
//
// Parameters:
//   - src: the frame source to pull from.
//
// Returns:
//   - *Sink: the sink.
//   - error: always nil.
func (s *Sink) open(_ context.Context, _ output.Options, src output.FrameSource) (*Sink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.src = src

	return s, nil
}
