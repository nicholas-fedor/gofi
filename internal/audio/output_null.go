// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package audio

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// Output is the [Sink] of binaries built with the e2e tag, which end-to-end tests run on machines
// without an audio device. It opens no device: a clock goroutine pulls frames from the source in
// real time through the same byte stream a device reads, and drops them, so playback advances as
// it would on a device.
type Output struct {
	// reader turns the frame source into the device byte stream.
	reader *pcmReader
	// chunk is the read buffer of one pull.
	chunk []byte
	// rate is the output sample rate.
	rate int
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

var _ Sink = (*Output)(nil)

// Open returns a paused null sink that pulls frames from src until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the clock goroutine.
//   - opts: output configuration, of which only the sample rate matters.
//   - src: the frame source, called from the clock goroutine.
//
// Returns:
//   - *Output: the sink.
//   - error: always nil, because there is no device to fail.
func Open(ctx context.Context, opts Options, src FrameSource) (*Output, error) {
	out := &Output{
		reader:  newPCMReader(src),
		chunk:   make([]byte, nullChunk*bytesPerFrame),
		rate:    opts.sampleRate(),
		mu:      sync.Mutex{},
		playing: atomic.Bool{},
	}

	// The clock stops with ctx, which outlives the player as a device would.
	go out.run(ctx)

	return out, nil
}

// Buffered returns 0, because frames count as played when they are pulled.
func (*Output) Buffered() int {
	return 0
}

// Device returns what the output plays through: no device, at its sample rate and format.
//
// Returns:
//   - Device: the device, named null.
func (s *Output) Device() Device {
	return Device{Backend: nullBackend, Format: sampleFormat, SampleRate: s.rate}
}

// Err returns nil, because there is no device to fail.
func (*Output) Err() error {
	return nil
}

// Flush runs fn while no pull is in flight. Nothing is buffered, so there is nothing to discard.
func (s *Output) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reader.onFlush = fn

	// pcmReader.Seek runs fn and never fails, as with the device player.
	_, _ = s.reader.Seek(0, io.SeekStart) //nolint:errcheck // pcmReader.Seek never fails.

	s.reader.onFlush = nil
}

// Pause stops the clock pulling frames.
func (s *Output) Pause() {
	s.playing.Store(false)
}

// Play starts or resumes the clock pulling frames.
func (s *Output) Play() {
	s.playing.Store(true)
}

// SampleRate returns the output sample rate.
func (s *Output) SampleRate() int {
	return s.rate
}

// SetVolume does nothing, because no sound is made.
func (*Output) SetVolume(float64) {}

// pull reads frames from the source in chunks, holding the lock for one chunk at a time.
//
// Parameters:
//   - frames: how many frames to read.
func (s *Output) pull(frames int) {
	for frames > 0 {
		count := min(frames, nullChunk)

		frames -= count

		s.mu.Lock()

		_, _ = s.reader.Read(s.chunk[:count*bytesPerFrame]) //nolint:errcheck // pcmReader.Read never fails.
		s.mu.Unlock()
	}
}

// run pulls the frames that each tick is due while the sink plays, until ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the clock.
func (s *Output) run(ctx context.Context) {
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
				s.pull(int(int64(s.rate) * int64(elapsed) / int64(time.Second)))
			}
		}
	}
}
