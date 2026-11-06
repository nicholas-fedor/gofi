// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"encoding/binary"
	"time"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// FLAC fixture values. A file is mono 16-bit silence at 8 kHz, in frames of 4,096 samples, each
// one constant subframe. It has a STREAMINFO block and nothing else, so it has no seek table.
const (
	// flacRate is the sample rate.
	flacRate = 8000
	// flacBlock is how many samples one frame holds, the last frame excepted.
	flacBlock = 4096
	// flacBits is the sample size.
	flacBits = 16
	// flacStreamInfoSize is the size of the STREAMINFO block's body.
	flacStreamInfoSize = 34
	// flacMD5Size is the size of the STREAMINFO block's MD5 of the samples, all zero for none.
	flacMD5Size = 16
	// byteBits is how many bits a byte holds, which each CRC steps through.
	byteBits = 8
	// flacLastBlock marks the last metadata block in its header's first byte.
	flacLastBlock = 0x80
	// flacSync is the frame sync code, with a fixed block size.
	flacSync = 0xFFF8
	// flacFullBlock is the block size code of 4,096 samples.
	flacFullBlock = 0b1100
	// flacShortBlock is the block size code of a block whose size minus one follows the frame
	// number in 16 bits.
	flacShortBlock = 0b0111
	// flacRate8k is the sample rate code of 8 kHz.
	flacRate8k = 0b0100
	// flacMono16 is the frame header byte of one channel of 16-bit samples.
	flacMono16 = 0b0000_1000
	// flacCRC8Poly is the polynomial of the frame header's CRC-8, x^8 + x^2 + x + 1.
	flacCRC8Poly = 0x07
	// flacCRC16Poly is the polynomial of the frame's CRC-16, x^16 + x^15 + x^2 + 1.
	flacCRC16Poly = 0x8005
	// flacType is the media type of a FLAC file.
	flacType = "audio/flac"
)

// flacFile returns a FLAC file of silence that plays for length, with no seek table, so a
// server's song in it cannot be opened partway through by byte ranges.
//
// Parameters:
//   - length: how long the file plays.
//
// Returns:
//   - []byte: the file.
func flacFile(length time.Duration) []byte {
	samples := media.FrameCount(length, flacRate)

	var file []byte

	file = append(file, "fLaC"...)
	file = append(file, flacLastBlock, 0, 0, flacStreamInfoSize)
	file = binary.BigEndian.AppendUint16(file, flacBlock)
	file = binary.BigEndian.AppendUint16(file, flacBlock)
	file = append(file, 0, 0, 0, 0, 0, 0)
	// The sample rate takes 20 bits, the channels less one 3 and the sample size less one 5,
	// before the 36 bits of the sample count.
	//nolint:gosec // Fixtures are short.
	file = binary.BigEndian.AppendUint64(file, flacRate<<44|(flacBits-1)<<36|uint64(samples))
	file = append(file, make([]byte, flacMD5Size)...)

	for frame, start := rune(0), 0; start < samples; frame, start = frame+1, start+flacBlock {
		file = append(file, flacFrame(frame, min(samples-start, flacBlock))...)
	}

	return file
}

// flacFrame returns one frame of silence.
//
// Parameters:
//   - number: the frame's number, from 0.
//   - samples: how many samples it holds, at most 4,096.
//
// Returns:
//   - []byte: the frame.
func flacFrame(number rune, samples int) []byte {
	frame := binary.BigEndian.AppendUint16(nil, flacSync)

	if samples == flacBlock {
		frame = append(frame, flacFullBlock<<4|flacRate8k, flacMono16)
		frame = utf8.AppendRune(frame, number)
	} else {
		frame = append(frame, flacShortBlock<<4|flacRate8k, flacMono16)
		frame = utf8.AppendRune(frame, number)
		frame = binary.BigEndian.AppendUint16(frame, uint16(samples-1)) //nolint:gosec // At most 4,095.
	}

	// The header's CRC follows it. The subframe is a constant one of 0, with no wasted bits,
	// whose value takes 16 bits.
	frame = append(frame, flacCRC8(frame), 0, 0, 0)

	return binary.BigEndian.AppendUint16(frame, flacCRC16(frame))
}

// flacCRC8 returns the CRC-8 of a frame header.
//
// Parameters:
//   - data: the header.
//
// Returns:
//   - byte: the CRC.
func flacCRC8(data []byte) byte {
	var crc byte

	for _, b := range data {
		crc ^= b

		for range byteBits {
			if crc&0x80 != 0 {
				crc = crc<<1 ^ flacCRC8Poly
			} else {
				crc <<= 1
			}
		}
	}

	return crc
}

// flacCRC16 returns the CRC-16 of a frame.
//
// Parameters:
//   - data: the frame up to its CRC.
//
// Returns:
//   - uint16: the CRC.
func flacCRC16(data []byte) uint16 {
	var crc uint16

	for _, b := range data {
		crc ^= uint16(b) << byteBits

		for range byteBits {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ flacCRC16Poly
			} else {
				crc <<= 1
			}
		}
	}

	return crc
}
