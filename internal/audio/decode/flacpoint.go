// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bufio"
	"encoding/binary"
)

// The start of a FLAC stream that starts partway through a track. It has the fLaC signature, a
// STREAMINFO block, and a seek table of one point.
const (
	// flacPointAt is where the header of the seek table starts.
	flacPointAt = 42
	// flacPointHeader is the header of a seek table that has one point and is the last metadata
	// block.
	flacPointHeader = "\x83\x00\x00\x12"
	// flacPointSample is where the point's sample starts.
	flacPointSample = flacPointAt + len(flacPointHeader)
	// flacPointOffset is where the point's offset from the first frame starts.
	flacPointOffset = flacPointSample + 8
	// flacPointEnd is where the table ends.
	flacPointEnd = flacPointSample + 18
)

// flacPoint returns the sample the first frame starts at in a stream that starts partway through a
// track. It leaves the stream's bytes in place.
//
// Parameters:
//   - src: the stream, before anything is read from it.
//
// Returns:
//   - int64: the sample, or 0 for a stream that does not start with a seek table of its first frame
//     alone.
func flacPoint(src *bufio.Reader) int64 {
	head, err := src.Peek(flacPointEnd)
	if err != nil || string(head[:4]) != "fLaC" || string(head[flacPointAt:flacPointSample]) != flacPointHeader {
		return 0
	}

	if binary.BigEndian.Uint64(head[flacPointOffset:]) != 0 {
		return 0
	}

	// A placeholder point has the highest number there is, which turns into -1.
	return max(int64(binary.BigEndian.Uint64(head[flacPointSample:])), 0) //nolint:gosec // See above.
}
