// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"errors"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
)

// testRate makes one frame one millisecond.
const testRate = 1000

// errBroken is the error seqStream reports when it fails mid-track.
var errBroken = errors.New("broken stream")

// seqStream yields frames whose left channel is the frame index and right channel is the id.
type seqStream struct {
	err     error
	id      float64
	frames  int
	pos     int
	failAt  int
	stalled bool
	closed  bool
}

// Stream writes the next frames and stops at the end or the failure point, and writes nothing while
// stalled.
//
// Parameters:
//   - samples: the frames to fill.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream.
func (s *seqStream) Stream(samples [][2]float64) (int, bool) {
	if s.stalled {
		return 0, true
	}

	end := s.frames
	if s.failAt > 0 {
		end = min(end, s.failAt)
	}

	if s.pos >= end {
		if s.failAt > 0 && s.pos >= s.failAt {
			s.err = errBroken
		}

		return 0, false
	}

	n := min(len(samples), end-s.pos)
	for i := range n {
		samples[i] = [2]float64{float64(s.pos + i), s.id}
	}

	s.pos += n

	return n, true
}

// Err returns the error set when the stream failed.
//
// Returns:
//   - error: the failure, or nil.
func (s *seqStream) Err() error { return s.err }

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

// Close records that the stream was closed.
//
// Returns:
//   - error: always nil.
func (s *seqStream) Close() error {
	s.closed = true

	return nil
}

// Seek moves to frame p.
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

// seqTrack returns a seekable track with a length in frames and a sample rate.
//
// Parameters:
//   - id: the value of the track's right channel, which tells it apart.
//   - frames: the length in frames.
//   - rate: the sample rate in Hz.
//
// Returns:
//   - *Track: the track.
//   - *seqStream: the stream behind it.
func seqTrack(id float64, frames, rate int) (*Track, *seqStream) {
	stream := &seqStream{id: id, frames: frames}
	dec := &decode.Decoded{
		Stream:   stream,
		Format:   beep.Format{SampleRate: beep.SampleRate(rate), NumChannels: 2, Precision: 2},
		Frames:   frames,
		Seekable: true,
	}

	return NewTrack(dec, 1), stream
}

// pull streams total frames in uneven chunks, like a device read loop.
//
// Parameters:
//   - e: the engine.
//   - total: how many frames to stream.
//
// Returns:
//   - [][2]float64: the frames.
func pull(e *Engine, total int) [][2]float64 {
	out := make([][2]float64, 0, total)
	sizes := []int{7, 1500, 333, 64}

	for i := 0; len(out) < total; i++ {
		buf := make([][2]float64, min(sizes[i%len(sizes)], total-len(out)))
		e.Stream(buf)
		out = append(out, buf...)
	}

	return out
}

// ms converts a frame count at the 1 kHz test rate to a duration.
//
// Parameters:
//   - frames: the frame count.
//
// Returns:
//   - time.Duration: the duration.
func ms(frames int) time.Duration {
	return time.Duration(frames) * time.Millisecond
}

// followingEngine returns an idle engine that plays each track at its own rate.
//
// Parameters:
//   - rate: the rate the output runs at when the engine starts.
//
// Returns:
//   - *Engine: the engine.
func followingEngine(rate int) *Engine {
	engine := newEngine(rate)
	engine.follow = true

	return engine
}
