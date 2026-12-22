// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package output

import (
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// newFollowingOutput opens the first device stream at the options' rate and starts the pump,
// paused, until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the pump, which closes the device as it stops.
//   - opts: output configuration, with the first rate and how much audio the ring takes.
//   - src: the frame source, called from the pump.
//   - open: opens a device stream.
//   - backend: names the sound system.
//   - release: closes the device connection once the pump stops.
//
// Returns:
//   - *Following: the sink.
//   - error: the failure opening the first stream.
func newFollowingOutput(
	ctx context.Context, opts *Options, src FrameSource, open deviceOpener, backend string, release func(),
) (*Following, error) {
	buffer := opts.StreamBuffer
	if buffer <= 0 {
		buffer = followBuffer
	}

	var follower RateFollower

	if rates, ok := src.(RateFollower); ok {
		follower = rates
	}

	out := &Following{
		ring:   newFrameRing(audio.FrameCount(buffer, maxFollowRate)),
		wake:   make(chan struct{}, 1),
		volume: atomic.Uint64{}, playing: atomic.Bool{},
		stream: nil, src: src, follower: follower, failure: nil, open: open, release: release,
		backend: backend, pulled: make([][2]float64, followChunk), buffer: buffer,
		rate: atomic.Int64{}, mu: sync.Mutex{}, errMu: sync.Mutex{},
	}

	out.volume.Store(math.Float64bits(1))

	stream, err := open(opts.sampleRate(), out.newFill())
	if err != nil {
		return nil, fmt.Errorf("open audio device: %w", err)
	}

	out.use(stream)

	// The pump runs until the context ends. That context is the output's lifetime, since gofi opens
	// one output and keeps it for every track.
	go out.run(ctx)

	return out, nil
}

// fail records the device's failure, unless one is already recorded.
//
// Parameters:
//   - err: the failure.
func (s *Following) fail(err error) {
	s.errMu.Lock()
	defer s.errMu.Unlock()

	if s.failure == nil {
		s.failure = err
	}
}

// fill pulls frames from the source into the ring while the sink plays and the ring has room.
//
// It pulls nothing while the source requests another rate, since the source would stream only
// silence.
//
// Returns:
//   - int: the rate the source requests, or 0.
func (s *Following) fill() int {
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

// run pulls frames into the ring and switches the rate when the source asks, until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the pump.
func (s *Following) run(ctx context.Context) {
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
func (s *Following) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.stream.Close()
	s.release()
}

// switchRate lets the device play the frames in the ring and in the device, then replaces the
// stream with one at the rate the source requests.
//
// A device that refuses the rate keeps the old one, and the source resamples to it.
//
// A flush while the ring drains, such as a skip, may change the rate the source requests, which the
// switch then follows. The streams change outside the lock, so a sound server that never starts the
// new stream stops the sound and holds up no flush. The pump then wakes at once to fill the ring.
//
// Parameters:
//   - ctx: ends the wait for the ring to drain.
//   - tick: wakes the wait while nothing else does.
func (s *Following) switchRate(ctx context.Context, tick <-chan time.Time) {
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
		// The wait above took the flush's wake, and the ring it emptied still needs frames.
		s.poke()

		return
	}

	old := s.stream
	old.Stop()

	// The frames the device has taken play out before the stream closes.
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
	s.poke()
}

// use makes stream the device stream, sized to its rate.
//
// It tells the source the rate.
//
// Parameters:
//   - stream: the new stream.
func (s *Following) use(stream deviceStream) {
	s.stream = stream
	s.rate.Store(int64(stream.Rate()))
	s.ring.reset(audio.FrameCount(s.buffer, stream.Rate()))

	if s.follower != nil {
		s.follower.SetRate(stream.Rate())
	}
}

// wantRate returns the rate the source requests.
//
// Returns:
//   - int: the rate, or 0 when the source requests none or follows no rate.
func (s *Following) wantRate() int {
	if s.follower == nil {
		return 0
	}

	return s.follower.WantRate()
}
