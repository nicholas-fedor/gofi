// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// deviceStream is one stream of the output device at one rate, which a [Following] plays through
// and replaces to change rates.
type deviceStream interface {
	// Rate returns the rate the stream runs at, which the device may have chosen.
	Rate() int
	// Latency returns how long the device takes to play the frames it has taken.
	Latency() time.Duration
	// Stop stops the stream asking for frames, while those it has taken still play.
	Stop()
	// Close closes the stream.
	Close()
	// Err returns the device's failure, or nil.
	Err() error
}

// deviceOpener opens a device stream at a rate. The stream asks fill for its frames, as interleaved
// float32 samples, from the device's own goroutine.
type deviceOpener func(rate int, fill func(samples []float32)) (deviceStream, error)

// Following is the [Sink] that follows its source's rate, such as an engine that plays each track
// at its own rate.
//
// The pump is a goroutine that pulls frames from the source into a ring, which the device stream
// drains. When the source requests another rate, the pump lets the device play out the frames
// already pulled and then opens a stream at that rate.
type Following struct {
	// feed is what the device streams read, which the pump fills.
	feed

	// stream is the device stream, which only the pump touches once it runs.
	stream deviceStream
	// src is the frame source.
	src FrameSource
	// follower is the source when it follows its tracks' rates, or nil.
	follower RateFollower
	// failure is the device's failure, which errMu guards.
	failure error
	// open opens a device stream.
	open deviceOpener
	// release closes the device connection once the pump stops.
	release func()
	// backend names the sound system the streams play through.
	backend string
	// pulled is the pump's read buffer.
	pulled [][2]float64
	// buffer is how much audio the ring holds.
	buffer time.Duration
	// rate is the output's rate.
	rate atomic.Int64
	// mu is locked for each pull, each flush, and the install of a new stream, so none of them runs
	// during another.
	mu sync.Mutex
	// errMu guards failure.
	errMu sync.Mutex
}

// Tuning of the following output.
const (
	// followBuffer is how much audio the ring holds when the options set no length.
	followBuffer = 150 * time.Millisecond
	// followTick is how often the pump checks the device stream, which gives no sign when it fails.
	// Everything that makes room in the ring wakes the pump itself.
	followTick = 250 * time.Millisecond
	// followChunk is the most frames one pull reads, which keeps the lock under the audio thread
	// limit.
	followChunk = 1024
)

// errNoFollowing is returned by OpenFollowing where no output can follow its tracks' rates, such as
// a system without PulseAudio or PipeWire.
var errNoFollowing = errors.New("no output that follows the tracks' rates")

var _ DeviceSink = (*Following)(nil)

// Device returns the sound system the output plays through, its format, and the rate it runs at
// now.
//
// Returns:
//   - Device: the device.
func (s *Following) Device() Device {
	return Device{Backend: s.backend, Format: sampleFormat, SampleRate: s.SampleRate()}
}

// Err returns the device's failure, which wraps [ErrDevice].
//
// Returns:
//   - error: the failure, or nil.
func (s *Following) Err() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()

	if s.failure != nil {
		return fmt.Errorf("audio output: %w: %w", ErrDevice, s.failure)
	}

	return nil
}

// Flush discards the frames pulled and not yet taken by the device, and then runs a function while
// no pull is in flight, while what the device holds plays out. A PulseAudio flush of the stream
// would stall it, waiting to fill again.
//
// Parameters:
//   - fn: runs between the discard and the next pull.
func (s *Following) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ring.reset(audio.FrameCount(s.buffer, s.SampleRate()))
	fn()
	s.poke()
}

// Follows reports that the output plays each track at its own rate.
//
// Returns:
//   - bool: always true.
func (*Following) Follows() bool {
	return true
}

// SampleRate returns the rate the output runs at now.
//
// Returns:
//   - int: the rate in frames per second.
func (s *Following) SampleRate() int {
	return int(s.rate.Load())
}
