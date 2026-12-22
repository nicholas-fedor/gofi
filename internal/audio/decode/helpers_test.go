// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"errors"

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

// drainAll reads a stream to its end in reads of size frames.
//
// Parameters:
//   - s: the stream.
//   - size: the size of each read, in frames.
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
