// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// The RIFF WAVE layout: a 12-byte RIFF header, then chunks of an 8-byte header and a body padded
// to an even length. The fmt chunk gives the frame size, and the data chunk holds the frames.
const (
	// riffMagic starts a RIFF file.
	riffMagic = "RIFF"
	// waveMagic names a RIFF file's form as WAVE.
	waveMagic = "WAVE"
	// riffFormAt is the offset of the form name.
	riffFormAt = 8
	// riffSizeAt is the offset of the RIFF size, which counts the file after it.
	riffSizeAt = 4
	// riffHeaderSize is the size of the RIFF header.
	riffHeaderSize = 12
	// riffSizeBase is how many bytes of the file the RIFF size does not count.
	riffSizeBase = 8
	// chunkHeaderSize is the size of a chunk header: the chunk ID and the body's length.
	chunkHeaderSize = 8
	// chunkSizeAt is the offset in a chunk header of the body's length.
	chunkSizeAt = 4
	// chunkAlign is what a chunk's length is padded to a multiple of.
	chunkAlign = 2
	// fmtChunk is the ID of the format chunk.
	fmtChunk = "fmt "
	// dataChunk is the ID of the chunk of frames.
	dataChunk = "data"
	// fmtSize is the size of the part of a format chunk read here.
	fmtSize = 16
	// fmtRateAt is the offset in a format chunk of the sample rate.
	fmtRateAt = 4
	// fmtAlignAt is the offset in a format chunk of the frame size.
	fmtAlignAt = 12
	// streamingSize is the data size of a WAV file written as a stream, whose real size is the
	// rest of the file.
	streamingSize = math.MaxUint32
)

// wav plans a WAV splice. The frame size turns the offset into an exact byte, and the file's own
// header goes in front, with its sizes cut to the frames that follow.
//
// Parameters:
//   - ctx: bounds the fetches of the header.
//   - offset: where to start.
//
// Returns:
//   - *Plan: the plan.
//   - error: an unreadable header failure for a header that is truncated or does not parse,
//     or the fetch failure.
func (f *file) wav(ctx context.Context, offset time.Duration) (*Plan, error) {
	rate, align := 0, 0

	for off := int64(riffHeaderSize); off <= maxHeader; {
		chunk, err := f.at(ctx, off, chunkHeaderSize)
		if err != nil {
			return nil, err
		}

		size := int64(binary.LittleEndian.Uint32(chunk[chunkSizeAt:]))
		body := off + chunkHeaderSize

		switch string(chunk[:chunkSizeAt]) {
		case fmtChunk:
			format, err := f.at(ctx, body, fmtSize)
			if err != nil {
				return nil, err
			}

			rate = int(binary.LittleEndian.Uint32(format[fmtRateAt:]))
			align = int(binary.LittleEndian.Uint16(format[fmtAlignAt:]))
		case dataChunk:
			if rate <= 0 || align <= 0 {
				return nil, fmt.Errorf("%w: WAV data comes before its format", errBadHeader)
			}

			return f.wavPlan(ctx, body, size, beep.SampleRate(rate), int64(align), offset)
		default:
		}

		// A chunk of odd length is padded to an even one.
		off = body + size + size%chunkAlign
	}

	return nil, fmt.Errorf("%w: WAV file has no data", errBadHeader)
}

// wavPlan plans the splice of a WAV file's data chunk.
//
// Parameters:
//   - ctx: bounds the fetch of the header.
//   - dataStart: the offset of the first frame.
//   - dataSize: the data chunk's size.
//   - rate: the sample rate.
//   - align: the frame size in bytes.
//   - offset: where to start.
//
// Returns:
//   - *Plan: the plan.
//   - error: an unreadable header failure for a header that is truncated or does not parse,
//     or the fetch failure.
func (f *file) wavPlan(
	ctx context.Context, dataStart, dataSize int64, rate beep.SampleRate, align int64, offset time.Duration,
) (*Plan, error) {
	if f.size >= 0 && (dataSize == streamingSize || dataStart+dataSize > f.size) {
		dataSize = f.size - dataStart
	}

	frames := dataSize / align
	if frames <= 0 || dataStart-riffSizeBase+dataSize > streamingSize {
		return nil, fmt.Errorf("%w: WAV data size %d", errBadHeader, dataSize)
	}

	// The last frame at most, so the range is never empty.
	frame := min(int64(rate.N(offset)), frames-1)
	left := (frames - frame) * align

	head, err := f.at(ctx, 0, int(dataStart))
	if err != nil {
		return nil, err
	}

	prefix := slices.Clone(head)

	// Both sizes fit in 32 bits, as the check on the data size above makes sure.
	binary.LittleEndian.PutUint32(prefix[dataStart-chunkSizeAt:], uint32(left))             //nolint:gosec // See above.
	binary.LittleEndian.PutUint32(prefix[riffSizeAt:], uint32(dataStart-riffSizeBase+left)) //nolint:gosec // See above.

	first := dataStart + frame*align

	return &Plan{
		align: nil, Codec: media.CodecWAV, prefix: prefix, First: first, Last: first + left - 1,
		Start: rate.D(int(frame)), Length: rate.D(int(frames)),
	}, nil
}
