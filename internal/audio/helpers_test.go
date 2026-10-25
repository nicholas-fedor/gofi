// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"errors"
	"time"

	"github.com/gopxl/beep/v2"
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

// Stream writes the next frames, stops at the end or failure point, and writes nothing
// while stalled.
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
func (s *seqStream) Err() error { return s.err }

// Len returns the stream length in frames.
func (s *seqStream) Len() int { return s.frames }

// Position returns the next frame index.
func (s *seqStream) Position() int { return s.pos }

// Close records that the stream was closed.
func (s *seqStream) Close() error {
	s.closed = true

	return nil
}

// Seek moves to frame p.
func (s *seqStream) Seek(p int) error {
	s.pos = p

	return nil
}

// seqTrack returns a seekable track with the given length in frames at rate.
func seqTrack(id float64, frames, rate int) (*Track, *seqStream) {
	stream := &seqStream{id: id, frames: frames}
	dec := &Decoded{
		Stream:   stream,
		Format:   beep.Format{SampleRate: beep.SampleRate(rate), NumChannels: 2, Precision: 2},
		Frames:   frames,
		Seekable: true,
	}

	return NewTrack(dec, 1), stream
}

// pull streams total frames in uneven chunks, like a device read loop.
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

// ms converts a frame count at testRate to a duration.
func ms(frames int) time.Duration {
	return time.Duration(frames) * time.Millisecond
}

// drainAll reads a stream to its end in reads of size frames.
//
// Parameters:
//   - s: the stream.
//   - size: the frames a read asks for.
//
// Returns:
//   - [][2]float64: every frame.
func drainAll(s beep.Streamer, size int) [][2]float64 {
	var out [][2]float64

	buf := make([][2]float64, size)

	for {
		n, ok := s.Stream(buf)
		out = append(out, buf[:n]...)

		if !ok {
			return out
		}
	}
}
