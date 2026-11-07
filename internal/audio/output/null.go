// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Null is the [Sink] the end-to-end tests play into, on machines without an audio device. It
// opens no device. A clock goroutine pulls frames from the source in real time through the same
// byte stream a device reads. It drops them, so playback advances as it would on a device. A
// source that follows its tracks' rates switches the null output's rate at once whenever it asks.
type Null struct {
	// reader turns the frame source into the device byte stream.
	reader *pcmReader
	// follower is the source when it follows its tracks' rates, or nil.
	follower RateFollower
	// chunk is the read buffer of one pull.
	chunk []byte
	// rate is the output sample rate.
	rate atomic.Int64
	// mu is held across each pull and each flush, so a flush never runs during a Stream call.
	mu sync.Mutex
	// playing reports whether the clock pulls frames.
	playing atomic.Bool
}

// Clock of the null output.
const (
	// nullTick is how often the clock pulls frames.
	nullTick = 10 * time.Millisecond
	// nullChunk is the most frames one pull reads, which keeps the lock under the audio thread
	// limit.
	nullChunk = 1024
	// nullBacklog is the most ticks of frames the clock catches up after a late tick.
	nullBacklog = 4
	// nullBackend names the null output, which plays to no device.
	nullBackend = "null"
)

var _ Sink = (*Null)(nil)

// OpenNull returns a paused null sink that pulls frames from src until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the clock goroutine.
//   - opts: output configuration, of which only the sample rate matters.
//   - src: the frame source, called from the clock goroutine.
//
// Returns:
//   - *Null: the sink.
//   - error: always nil, because there is no device to fail.
func OpenNull(ctx context.Context, opts Options, src FrameSource) (*Null, error) {
	var follower RateFollower

	if rates, ok := src.(RateFollower); ok {
		follower = rates
	}

	out := &Null{
		reader:   newPCMReader(src),
		follower: follower,
		chunk:    make([]byte, nullChunk*bytesPerFrame),
		rate:     atomic.Int64{},
		mu:       sync.Mutex{},
		playing:  atomic.Bool{},
	}

	out.rate.Store(int64(opts.sampleRate()))

	// The clock stops with ctx, which outlives the player as a device would.
	go out.run(ctx)

	return out, nil
}

// Buffered returns 0, because frames count as played when they are pulled.
func (*Null) Buffered() int {
	return 0
}

// Device returns what the output plays through: no device, at its sample rate and format.
//
// Returns:
//   - Device: the device, named null.
func (s *Null) Device() Device {
	return Device{Backend: nullBackend, Format: sampleFormat, SampleRate: s.SampleRate()}
}

// Err returns nil, because there is no device to fail.
func (*Null) Err() error {
	return nil
}

// Flush runs fn while no pull is in flight. Nothing is buffered, so there is nothing to discard.
func (s *Null) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reader.onFlush = fn

	// pcmReader.Seek runs fn and never fails, as with the device player.
	_, _ = s.reader.Seek(0, io.SeekStart) //nolint:errcheck // pcmReader.Seek never fails.

	s.reader.onFlush = nil
}

// Pause stops the clock pulling frames.
func (s *Null) Pause() {
	s.playing.Store(false)
}

// Play starts or resumes the clock pulling frames.
func (s *Null) Play() {
	s.playing.Store(true)
}

// SampleRate returns the output sample rate.
func (s *Null) SampleRate() int {
	return int(s.rate.Load())
}

// SetVolume does nothing, because no sound is made.
func (*Null) SetVolume(float64) {}

// pull reads frames from the source in chunks, holding the lock for one chunk at a time. The
// output switches to the rate the source asks for after the chunk that asked.
//
// Parameters:
//   - frames: how many frames to read.
func (s *Null) pull(frames int) {
	for frames > 0 {
		count := min(frames, nullChunk)

		frames -= count

		s.mu.Lock()

		_, _ = s.reader.Read(s.chunk[:count*bytesPerFrame]) //nolint:errcheck // pcmReader.Read never fails.

		if s.follower != nil {
			if want := s.follower.WantRate(); want != 0 {
				s.rate.Store(int64(want))
				s.follower.SetRate(want)
			}
		}

		s.mu.Unlock()
	}
}

// run pulls the frames that each tick is due while the sink plays, until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the clock.
func (s *Null) run(ctx context.Context) {
	ticker := time.NewTicker(nullTick)
	defer ticker.Stop()

	last := time.Now()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			elapsed := min(now.Sub(last), nullBacklog*nullTick)

			last = now

			if s.playing.Load() {
				s.pull(audio.FrameCount(elapsed, int(s.rate.Load())))
			}
		}
	}
}
