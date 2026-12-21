// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"fmt"
)

// The FLAC stream header is the fLaC signature and then metadata blocks, the first of which is
// always STREAMINFO.
const (
	// flacMagic starts a FLAC stream.
	flacMagic = "fLaC"
	// flacBlockHeaderSize is the size of a metadata block header, which has the last-block flag and
	// the block type in one byte and then a 24-bit length.
	flacBlockHeaderSize = 4
	// flacTypeMask selects the block type from the first header byte.
	flacTypeMask = 0x7f
	// flacLengthMask selects the 24-bit block length from the 32-bit block header.
	flacLengthMask = 0xffffff
	// flacStreamInfo is the block type of STREAMINFO.
	flacStreamInfo = 0
	// flacStreamInfoSize is the size of a STREAMINFO block.
	flacStreamInfoSize = 34
	// flacPackedAt is the offset in STREAMINFO of the 32 bits that hold the 20-bit sample rate,
	// the 3-bit channel count less one, the 5-bit bit depth less one, and 4 bits of the length.
	flacPackedAt = 10
	// flacRateShift moves the sample rate to the bottom of the packed bits.
	flacRateShift = 12
	// flacDepthShift moves the bit depth less one to the bottom of the packed bits.
	flacDepthShift = 4
	// flacDepthMask selects the bit depth less one.
	flacDepthMask = 0x1f
	// flacSamplesHigh masks the top four bits of the sample count in the packed word.
	flacSamplesHigh = 0xf
	// flacSamplesAt is where the low 32 bits of the sample count start in STREAMINFO.
	flacSamplesAt = flacPackedAt + 4
)

// flac reads the STREAMINFO block of a FLAC stream.
//
// Parameters:
//   - off: the offset of the first byte after the fLaC signature.
//
// Returns:
//   - Info: the codec, bit depth, and sample rate.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) flac(off int64) (Info, error) {
	block, err := s.read(off, flacBlockHeaderSize+flacStreamInfoSize)
	if err != nil {
		return Info{}, err
	}

	if block[0]&flacTypeMask != flacStreamInfo {
		return Info{}, fmt.Errorf("%w: FLAC stream does not start with STREAMINFO", ErrUnrecognized)
	}

	if binary.BigEndian.Uint32(block)&flacLengthMask < flacStreamInfoSize {
		return Info{}, fmt.Errorf("%w: FLAC STREAMINFO is too short", ErrUnrecognized)
	}

	packed := binary.BigEndian.Uint32(block[flacBlockHeaderSize+flacPackedAt:])

	rate := packed >> flacRateShift
	if rate == 0 {
		return Info{}, fmt.Errorf("%w: FLAC stream has no sample rate", ErrUnrecognized)
	}

	// The 36-bit sample count starts in the low bits of the packed word and goes on in the
	// next one.
	low := binary.BigEndian.Uint32(block[flacBlockHeaderSize+flacSamplesAt:])

	return Info{
		Codec:      codecFLAC,
		BitDepth:   int(packed>>flacDepthShift&flacDepthMask) + 1,
		SampleRate: int(rate),
		InputRate:  0,
		Samples:    int64(packed&flacSamplesHigh)<<32 | int64(low),
	}, nil
}
