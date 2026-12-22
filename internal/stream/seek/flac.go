// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// seekPoint is a SEEKTABLE entry, with the first sample of a frame and where the frame starts,
// counted from the first frame.
type seekPoint struct {
	// sample is the frame's first sample.
	sample uint64
	// offset is the frame's offset from the first frame.
	offset uint64
	// samples is how many samples the frame has.
	samples uint16
}

// A FLAC file has the fLaC signature, then metadata blocks of a 4-byte header and a body, then the
// frames. The first metadata block is STREAMINFO, and the last has the last-block flag.
const (
	// flacMagic starts a FLAC stream.
	flacMagic = "fLaC"
	// blockHeaderSize is the size of a metadata block header.
	blockHeaderSize = 4
	// lastBlock is the flag of the last metadata block.
	lastBlock = 0x80
	// blockTypeMask selects a block header's type.
	blockTypeMask = 0x7f
	// blockLengthMask selects a block header's 24-bit body length.
	blockLengthMask = 0xffffff
	// streamInfoType is the block type of STREAMINFO.
	streamInfoType = 0
	// seekTableType is the block type of SEEKTABLE.
	seekTableType = 3
	// streamInfoSize is the size of a STREAMINFO body.
	streamInfoSize = 34
	// blockSizeAt is the offset in STREAMINFO of the largest block size.
	blockSizeAt = 2
	// packedAt is the offset in STREAMINFO of the 32 bits that hold the 20-bit sample rate, the
	// channels, the bit depth, and the top 4 bits of the 36-bit sample count.
	packedAt = 10
	// samplesAt is the offset in STREAMINFO of the low 32 bits of the sample count.
	samplesAt = 14
	// rateShift moves the sample rate to the bottom of the packed bits.
	rateShift = 12
	// samplesHighMask selects the top bits of the sample count from the packed bits.
	samplesHighMask = 0xf
	// samplesHighShift moves the top bits of the sample count into place.
	samplesHighShift = 32
	// seekPointSize is the size of a SEEKTABLE entry.
	seekPointSize = 18
	// seekOffsetAt is the offset in a SEEKTABLE entry of the frame's offset.
	seekOffsetAt = 8
	// seekSamplesAt is the offset in a SEEKTABLE entry of the frame's sample count.
	seekSamplesAt = 16
	// placeholder is the sample number of a SEEKTABLE entry that points nowhere.
	placeholder = math.MaxUint64
	// maxBlocks is the most metadata blocks read before the frames.
	maxBlocks = 128
	// syncFirst is the first byte of a frame's sync code.
	syncFirst = 0xff
	// syncSecond is the second byte of a frame's sync code, without the blocking strategy bit.
	syncSecond = 0xf8
	// syncSecondMask clears the blocking strategy bit.
	syncSecondMask = 0xfe
	// syncSize is the size of a frame's sync code.
	syncSize = 2
)

// flac plans a FLAC splice.
//
// The SEEKTABLE gives the last frame at or before the offset. The STREAMINFO block and a SEEKTABLE of
// that frame alone go in front, which lets a decoder read the range as a stream of its own. The plan
// starts at that frame, and the caller drops the samples up to the offset.
//
// Parameters:
//   - ctx: bounds the fetches of the header.
//   - blocks: the offset of the first metadata block.
//   - offset: where to start.
//
// Returns:
//   - *Plan: the plan.
//   - error: [ErrUnspliceable] for a file without a SEEKTABLE, an unreadable header failure for
//     a header that is truncated or does not parse, or the fetch failure.
func (f *file) flac(ctx context.Context, blocks int64, offset time.Duration) (*Plan, error) {
	info, points, dataStart, err := f.flacBlocks(ctx, blocks)
	if err != nil {
		return nil, err
	}

	packed := binary.BigEndian.Uint32(info[packedAt:])
	rate := beep.SampleRate(packed >> rateShift)
	total := uint64(packed&samplesHighMask)<<samplesHighShift | uint64(binary.BigEndian.Uint32(info[samplesAt:]))

	if rate <= 0 {
		return nil, fmt.Errorf("%w: FLAC sample rate 0", errBadHeader)
	}

	target := uint64(max(rate.N(offset), 0))
	if total > 0 {
		target = min(target, total-1)
	}

	// The first frame starts at sample 0, so it serves when no point lies before the target.
	point := seekPoint{sample: 0, offset: 0, samples: binary.BigEndian.Uint16(info[blockSizeAt:])}
	usable := false

	for _, entry := range points {
		if entry.sample == placeholder {
			continue
		}

		usable = true

		if entry.sample <= target && entry.sample >= point.sample {
			point = entry
		}
	}

	if !usable {
		return nil, fmt.Errorf("%w: FLAC file has no SEEKTABLE", ErrUnspliceable)
	}

	// The table's one point says where the range starts, which a decoder needs when the header of the
	// range's first frame is damaged.
	prefix := make([]byte, 0, len(flacMagic)+blockHeaderSize+streamInfoSize+blockHeaderSize+seekPointSize)

	prefix = append(prefix, flacMagic...)
	prefix = append(prefix, streamInfoType, 0, 0, streamInfoSize)
	prefix = append(prefix, info...)
	prefix = append(prefix, lastBlock|seekTableType, 0, 0, seekPointSize)
	prefix = binary.BigEndian.AppendUint64(prefix, point.sample)
	prefix = binary.BigEndian.AppendUint64(prefix, 0)
	prefix = binary.BigEndian.AppendUint16(prefix, point.samples)

	// Offsets and sample counts of a real file fit, and a bad point fails the sync check.
	first := dataStart + int64(point.offset) //nolint:gosec // See above.
	start := rate.D(int(point.sample))       //nolint:gosec // See above.
	length := rate.D(int(total))             //nolint:gosec // See above.

	return &Plan{
		align: flacFrame, Codec: audio.CodecFLAC, prefix: prefix, First: first, Last: -1, Start: start, Length: length,
	}, nil
}

// flacBlocks reads STREAMINFO, the SEEKTABLE, and where the frames start from the metadata blocks.
// Other blocks, such as a cover picture, are skipped without being fetched.
//
// Parameters:
//   - ctx: bounds the fetches.
//   - off: the offset of the first block.
//
// Returns:
//   - []byte: the STREAMINFO body.
//   - []seekPoint: the SEEKTABLE's entries, or nil without one.
//   - int64: the offset of the first frame.
//   - error: an unreadable header failure for a header that is truncated or does not parse, or the
//     fetch failure.
func (f *file) flacBlocks(ctx context.Context, off int64) ([]byte, []seekPoint, int64, error) {
	var (
		info   []byte
		points []seekPoint
	)

	for range maxBlocks {
		head, err := f.at(ctx, off, blockHeaderSize)
		if err != nil {
			return nil, nil, 0, err
		}

		size := int64(binary.BigEndian.Uint32(head) & blockLengthMask)
		body := off + blockHeaderSize

		switch head[0] & blockTypeMask {
		case streamInfoType:
			info, err = f.at(ctx, body, streamInfoSize)
		case seekTableType:
			points, err = f.seekTable(ctx, body, size)
		default:
		}

		if err != nil {
			return nil, nil, 0, err
		}

		off = body + size

		if head[0]&lastBlock != 0 {
			if info == nil {
				return nil, nil, 0, fmt.Errorf("%w: FLAC file has no STREAMINFO", errBadHeader)
			}

			return info, points, off, nil
		}
	}

	return nil, nil, 0, fmt.Errorf("%w: FLAC metadata does not end", errBadHeader)
}

// seekTable reads a SEEKTABLE body.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - off: the offset of the body.
//   - size: the body's length.
//
// Returns:
//   - []seekPoint: the entries.
//   - error: an unreadable header failure for a header that is truncated or does not parse, or the
//     fetch failure.
func (f *file) seekTable(ctx context.Context, off, size int64) ([]seekPoint, error) {
	table, err := f.at(ctx, off, int(min(size, maxHeader+1)))
	if err != nil {
		return nil, err
	}

	points := make([]seekPoint, 0, len(table)/seekPointSize)

	for at := 0; at+seekPointSize <= len(table); at += seekPointSize {
		points = append(points, seekPoint{
			sample:  binary.BigEndian.Uint64(table[at:]),
			offset:  binary.BigEndian.Uint64(table[at+seekOffsetAt:]),
			samples: binary.BigEndian.Uint16(table[at+seekSamplesAt:]),
		})
	}

	return points, nil
}

// flacFrame checks that a range starts with a frame's sync code.
//
// Parameters:
//   - r: the range.
//
// Returns:
//   - [io.Reader]: the range from its first byte.
//   - error: an unreadable header failure when the range does not start with a frame, or the read
//     failure.
func flacFrame(r io.Reader) (io.Reader, error) {
	buffered := bufio.NewReader(r)

	sync, err := buffered.Peek(syncSize)
	if err != nil {
		return nil, fmt.Errorf("read frame: %w", err)
	}

	if sync[0] != syncFirst || sync[1]&syncSecondMask != syncSecond {
		return nil, fmt.Errorf("%w: FLAC seek point is not a frame", errBadHeader)
	}

	return buffered, nil
}
