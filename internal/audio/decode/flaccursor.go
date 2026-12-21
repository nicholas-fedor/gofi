// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import "errors"

// flacCursor reads the bytes of one frame from the buffer without taking them out of it.
type flacCursor struct {
	// frames holds the buffer.
	frames *flacFrames
	// read is how many bytes of the frame were read.
	read int
	// limit is the most bytes the frame may take.
	limit int
}

// errFlacFrameLong is returned for a frame that reads on past the most bytes it may take.
var errFlacFrameLong = errors.New("the frame is longer than its samples")

// Read reads the next bytes of the frame.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a failure for a frame that takes too many bytes, a bare [io.EOF] at the end of the
//     source, or the source's failure.
func (c *flacCursor) Read(dst []byte) (int, error) {
	if c.read+len(dst) > c.limit {
		return 0, errFlacFrameLong
	}

	held := c.frames.fill(c.read + len(dst))
	if len(held) <= c.read {
		return 0, c.frames.err
	}

	copied := copy(dst, held[c.read:])

	c.read += copied

	return copied, nil
}
