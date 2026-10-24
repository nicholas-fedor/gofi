// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// deviceStream is one stream of the output device at one rate, which a [FollowingOutput] plays
// through and replaces to change rates.
type deviceStream interface {
	// Rate returns the rate the stream runs at, which the device may have chosen.
	Rate() int
	// Latency returns how long the frames the device holds take to play.
	Latency() time.Duration
	// Stop stops the stream asking for frames. The frames it holds still play.
	Stop()
	// Close closes the stream.
	Close()
	// Err returns the device's failure, or nil.
	Err() error
}

// deviceOpener opens a device stream at a rate. The stream asks fill for its frames, as
// interleaved float32 samples, from the device's own goroutine.
type deviceOpener func(rate int, fill func(samples []float32)) (deviceStream, error)

// FollowingOutput is the [Sink] that follows its source's rate, such as an engine that plays
// each track at its own rate. A pump goroutine pulls frames from the source into a ring that the
// device stream drains, as a device player does. When the source asks for another rate, the pump
// lets the device play what it holds, then opens a stream at that rate.
type FollowingOutput struct {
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
	// ring holds the frames pulled and not yet played.
	ring *frameRing
	// wake wakes the pump when the device takes frames or the sink starts playing.
	wake chan struct{}
	// backend names the sound system the streams play through.
	backend string
	// pulled is the pump's read buffer.
	pulled [][2]float64
	// buffer is how much audio the ring holds.
	buffer time.Duration
	// rate is the output's rate.
	rate atomic.Int64
	// volume is the output gain the device ramps to, as the bits of a float64.
	volume atomic.Uint64
	// mu is held across each pull, each flush and the install of a new stream, so none of them
	// runs during another.
	mu sync.Mutex
	// errMu guards failure.
	errMu sync.Mutex
	// playing reports whether the device plays the ring's frames.
	playing atomic.Bool
}

// Tuning of the following output.
const (
	// followBuffer is how much audio the ring holds when the options name no length.
	followBuffer = 150 * time.Millisecond
	// followTick is how often the pump looks for room in the ring without being woken.
	followTick = 10 * time.Millisecond
	// followChunk is the most frames one pull reads, which keeps the lock under the audio thread
	// limit.
	followChunk = 1024
)

// ErrNoFollowing is returned by OpenFollowing where no output can follow its tracks' rates,
// such as a system without PulseAudio or PipeWire.
var ErrNoFollowing = errors.New("no output that follows the tracks' rates")

var _ DeviceSink = (*FollowingOutput)(nil)

// newFollowingOutput opens the first device stream at the options' rate and starts the pump,
// paused, until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the pump, which closes the device as it stops.
//   - opts: output configuration: the first rate and how much audio the ring holds.
//   - src: the frame source, called from the pump.
//   - open: opens a device stream.
//   - backend: names the sound system.
//   - release: closes the device connection once the pump stops.
//
// Returns:
//   - *FollowingOutput: the sink.
//   - error: the failure opening the first stream.
func newFollowingOutput(
	ctx context.Context, opts *Options, src FrameSource, open deviceOpener, backend string, release func(),
) (*FollowingOutput, error) {
	buffer := opts.StreamBuffer
	if buffer <= 0 {
		buffer = followBuffer
	}

	var follower RateFollower

	if rates, ok := src.(RateFollower); ok {
		follower = rates
	}

	out := &FollowingOutput{
		stream: nil, src: src, follower: follower, failure: nil, open: open, release: release,
		ring:    newFrameRing(framesIn(buffer, maxFollowRate)),
		wake:    make(chan struct{}, 1),
		backend: backend, pulled: make([][2]float64, followChunk), buffer: buffer,
		rate: atomic.Int64{}, volume: atomic.Uint64{}, mu: sync.Mutex{}, errMu: sync.Mutex{}, playing: atomic.Bool{},
	}

	out.volume.Store(math.Float64bits(1))

	stream, err := open(opts.sampleRate(), out.newFill())
	if err != nil {
		return nil, fmt.Errorf("open audio device: %w", err)
	}

	out.use(stream)

	// The pump stops with ctx, which outlives the player as a device would.
	go out.run(ctx)

	return out, nil
}

// Buffered returns the frames pulled from the source and not yet taken by the device.
//
// Returns:
//   - int: the frames.
func (s *FollowingOutput) Buffered() int {
	return s.ring.len()
}

// Device returns what the output plays through: its sound system, its format and the rate it
// runs at now.
//
// Returns:
//   - Device: the device.
func (s *FollowingOutput) Device() Device {
	return Device{Backend: s.backend, Format: sampleFormat, SampleRate: s.SampleRate()}
}

// Err returns the device's failure, which wraps [ErrDevice].
//
// Returns:
//   - error: the failure, or nil.
func (s *FollowingOutput) Err() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()

	if s.failure != nil {
		return fmt.Errorf("audio output: %w: %w", ErrDevice, s.failure)
	}

	return nil
}

// Flush discards the frames pulled and not yet taken by the device, then runs fn while no pull
// is in flight. What the device holds plays out, as it does through oto. A PulseAudio flush of
// the stream would stall it, waiting to fill again.
//
// Parameters:
//   - fn: runs between the discard and the next pull.
func (s *FollowingOutput) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ring.reset(framesIn(s.buffer, s.SampleRate()))
	fn()
	s.poke()
}

// Follows reports that the output plays each track at its own rate.
//
// Returns:
//   - bool: always true.
func (*FollowingOutput) Follows() bool {
	return true
}

// Pause stops the device playing the ring's frames, which stay for the next Play.
func (s *FollowingOutput) Pause() {
	s.playing.Store(false)
}

// Play starts or resumes the device playing the ring's frames.
func (s *FollowingOutput) Play() {
	s.playing.Store(true)
	s.poke()
}

// SampleRate returns the rate the output runs at now.
//
// Returns:
//   - int: the rate in frames per second.
func (s *FollowingOutput) SampleRate() int {
	return int(s.rate.Load())
}

// SetVolume sets the output gain the device ramps to over its next read. A gain that is not a
// positive number, such as NaN, mutes.
//
// Parameters:
//   - volume: the gain, where 1 is unity.
func (s *FollowingOutput) SetVolume(volume float64) {
	if !(volume > 0) || math.IsInf(volume, 1) {
		volume = 0
	}

	s.volume.Store(math.Float64bits(volume))
}

// fail records the device's failure, keeping the first one.
//
// Parameters:
//   - err: the failure.
func (s *FollowingOutput) fail(err error) {
	s.errMu.Lock()
	defer s.errMu.Unlock()

	if s.failure == nil {
		s.failure = err
	}
}

// fill pulls frames from the source into the ring while the sink plays and the ring has room.
// It pulls nothing while the source asks for another rate, which would only be silence.
//
// Returns:
//   - int: the rate the source asks the output to switch to, or 0.
func (s *FollowingOutput) fill() int {
	for s.playing.Load() {
		count := min(s.ring.room(), followChunk)
		if count == 0 {
			return 0
		}

		s.mu.Lock()

		want := s.wantRate()
		if want == 0 {
			s.src.Stream(s.pulled[:count])
			s.ring.write(s.pulled[:count])

			want = s.wantRate()
		}

		s.mu.Unlock()

		if want != 0 {
			return want
		}
	}

	return 0
}

// newFill returns the callback a device stream asks for frames with. It hands over the ring's
// frames, or silence while the sink is paused or the ring runs dry, at the volume it ramps to.
// Each stream's callback keeps its own gain, so the end of an old stream's last read never
// races the new stream's first.
//
// Returns:
//   - func([]float32): the callback.
func (s *FollowingOutput) newFill() func(samples []float32) {
	gain := math.Float64frombits(s.volume.Load())

	return func(samples []float32) {
		if !s.playing.Load() {
			clear(samples)

			return
		}

		frames := s.ring.read(samples)
		clear(samples[channels*frames:])

		gain = rampGain(samples, gain, math.Float64frombits(s.volume.Load()))

		s.poke()
	}
}

// poke wakes the pump without waiting.
func (s *FollowingOutput) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// run pulls frames into the ring and switches the rate when the source asks, until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the pump.
func (s *FollowingOutput) run(ctx context.Context) {
	ticker := time.NewTicker(followTick)

	defer ticker.Stop()
	defer s.shutdown()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}

		err := s.stream.Err()
		if err != nil {
			s.fail(err)

			continue
		}

		if s.fill() != 0 {
			s.switchRate(ctx, ticker.C)
		}
	}
}

// shutdown closes the device stream and the connection.
func (s *FollowingOutput) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.stream.Close()
	s.release()
}

// switchRate lets the device play what the ring and the device hold, then replaces the stream
// with one at the rate the source asks for. A device that refuses the rate keeps the old one,
// and the source resamples to it. A flush while the ring drains, such as a skip, may change what
// the source asks for, which the switch then follows. The streams change outside the lock, so a
// sound server that never starts the new stream silences the output and holds up no flush.
//
// Parameters:
//   - ctx: ends the wait for the ring to drain.
//   - tick: wakes the wait while nothing else does.
func (s *FollowingOutput) switchRate(ctx context.Context, tick <-chan time.Time) {
	for s.ring.len() > 0 {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-tick:
		}
	}

	s.mu.Lock()

	want := s.wantRate()
	s.mu.Unlock()

	if want == 0 {
		return
	}

	old := s.stream
	old.Stop()

	// The frames the device holds play out before the stream closes.
	select {
	case <-ctx.Done():
	case <-time.After(old.Latency()):
	}

	old.Close()

	stream, err := s.open(want, s.newFill())
	if err != nil {
		stream, err = s.open(s.SampleRate(), s.newFill())
	}

	if err != nil {
		s.fail(err)

		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.use(stream)
}

// use makes stream the device stream, sized to its rate, and tells the source the rate.
//
// Parameters:
//   - stream: the new stream.
func (s *FollowingOutput) use(stream deviceStream) {
	s.stream = stream
	s.rate.Store(int64(stream.Rate()))
	s.ring.reset(framesIn(s.buffer, stream.Rate()))

	if s.follower != nil {
		s.follower.SetRate(stream.Rate())
	}
}

// wantRate returns the rate the source asks for.
//
// Returns:
//   - int: the rate, or 0 when the source asks for none or follows no rate.
func (s *FollowingOutput) wantRate() int {
	if s.follower == nil {
		return 0
	}

	return s.follower.WantRate()
}

// framesIn returns how many frames last a time at a rate.
//
// Parameters:
//   - length: the time.
//   - rate: the rate.
//
// Returns:
//   - int: the frames.
func framesIn(length time.Duration, rate int) int {
	return int(int64(rate) * int64(length) / int64(time.Second))
}

// rampGain scales interleaved samples from one gain to another, changing a little each frame
// so a change of volume makes no click.
//
// Parameters:
//   - samples: the samples, two a frame.
//   - from: the gain the last read ended at.
//   - to: the gain to reach.
//
// Returns:
//   - float64: the gain the samples end at, which is to.
func rampGain(samples []float32, from, to float64) float64 {
	frames := len(samples) / channels

	for i := range frames {
		gain := to
		if from != to {
			gain = from + (to-from)*float64(i+1)/float64(frames)
		}

		samples[channels*i] *= float32(gain)
		samples[channels*i+1] *= float32(gain)
	}

	return to
}
