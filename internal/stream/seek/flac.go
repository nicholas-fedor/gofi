// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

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
	// streamInfoSize is the size of a STREAMINFO body.
	streamInfoSize = 34
	// seekPointSize is the size of a SEEKTABLE entry.
	seekPointSize = 18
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
	block, points, dataStart, err := f.flacBlocks(ctx, blocks)
	if err != nil {
		return nil, err
	}

	info, err := metadata.ParseStreamInfo(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errBadHeader, err)
	}

	rate := beep.SampleRate(info.SampleRate)
	if rate <= 0 {
		return nil, fmt.Errorf("%w: FLAC sample rate 0", errBadHeader)
	}

	if len(points) == 0 {
		return nil, fmt.Errorf("%w: FLAC file has no SEEKTABLE", ErrUnspliceable)
	}

	target := int64(max(rate.N(offset), 0))
	if info.Samples > 0 {
		target = min(target, info.Samples-1)
	}

	// The first frame starts at sample 0, so it serves when no point lies before the target.
	point := metadata.SeekPoint{Sample: 0, Offset: 0, BlockSize: info.MaxBlockSize}

	for _, entry := range points {
		if entry.Sample <= target && entry.Sample >= point.Sample {
			point = entry
		}
	}

	// The table's one point says where the range starts, which a decoder needs when the header of the
	// range's first frame is damaged.
	prefix := make([]byte, 0, len(flacMagic)+blockHeaderSize+streamInfoSize+blockHeaderSize+seekPointSize)

	prefix = append(prefix, flacMagic...)
	prefix = append(prefix, byte(metadata.TypeStreamInfo), 0, 0, streamInfoSize)
	prefix = append(prefix, block...)
	prefix = append(prefix, lastBlock|byte(metadata.TypeSeekTable), 0, 0, seekPointSize)
	prefix = binary.BigEndian.AppendUint64(prefix, uint64(point.Sample)) //nolint:gosec // A sample is never negative.
	prefix = binary.BigEndian.AppendUint64(prefix, 0)
	prefix = binary.BigEndian.AppendUint16(prefix, uint16(point.BlockSize)) //nolint:gosec // It comes from 16 bits.

	// A bad point fails the sync check.
	return &Plan{
		align: flacFrame, Codec: audio.CodecFLAC, prefix: prefix, First: dataStart + point.Offset, Last: -1,
		Start: rate.D(int(point.Sample)), Length: rate.D(int(info.Samples)),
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
//   - []metadata.SeekPoint: the SEEKTABLE's points, or nil without one.
//   - int64: the offset of the first frame.
//   - error: an unreadable header failure for a header that is truncated or does not parse, or the
//     fetch failure.
func (f *file) flacBlocks(ctx context.Context, off int64) ([]byte, []metadata.SeekPoint, int64, error) {
	var (
		info   []byte
		points []metadata.SeekPoint
	)

	for range maxBlocks {
		head, err := f.at(ctx, off, blockHeaderSize)
		if err != nil {
			return nil, nil, 0, err
		}

		size := int64(binary.BigEndian.Uint32(head) & blockLengthMask)
		body := off + blockHeaderSize

		switch metadata.Type(head[0] & blockTypeMask) {
		case metadata.TypeStreamInfo:
			info, err = f.at(ctx, body, streamInfoSize)
		case metadata.TypeSeekTable:
			var table []byte

			// A table past the most a part of the header may hold fails.
			table, err = f.at(ctx, body, int(min(size, maxHeader+1)))
			points = metadata.ParseSeekTable(table)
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
