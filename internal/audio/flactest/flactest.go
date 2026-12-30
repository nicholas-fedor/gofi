// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package flactest writes FLAC files for tests.
package flactest

import (
	"encoding/binary"
	"unicode/utf8"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// File is a FLAC file of 16-bit samples. Its frames are uncompressed.
type File struct {
	// Sample returns the sample of a channel at an index in the track. It is nil for a silent file,
	// whose frames take a few bytes each.
	Sample func(index, channel int) int16
	// Metadata are the metadata blocks after STREAMINFO.
	Metadata []Block
	// Rate is the sample rate in Hz.
	Rate int
	// Channels is the number of channels, from 1 to 8.
	Channels int
	// BlockSize is the number of samples each frame has for each channel. The last frame can have fewer.
	BlockSize int
	// Samples is the number of samples of each channel. They fill at most 55,295 frames.
	Samples int
}

// Block is a metadata block of a FLAC file.
type Block struct {
	// Body is the block's body.
	Body []byte
	// Type is the block's type.
	Type metadata.Type
}

// The layout of a FLAC file, after RFC 9639.
const (
	// magic starts the file.
	magic = "fLaC"
	// lastBlock flags the last metadata block.
	lastBlock = 0x80
	// typeShift puts a block's type in front of its 24-bit length.
	typeShift = 24
	// depth is the number of bits per sample.
	depth = 16
	// frameStart is the sync code of a frame in a stream whose frames have the same block size,
	// then the codes for a 16-bit block size at the header's end and the sample rate in STREAMINFO.
	frameStart = "\xff\xf8\x70"
	// depthCode is the code of 16-bit samples in a frame header.
	depthCode = 0b1000
	// verbatim is the header of a subframe with uncompressed samples.
	verbatim = 0b10
	// silentSubframe is a subframe with one sample of 0, which every sample of the block repeats.
	silentSubframe = "\x00\x00\x00"
	// crc8Poly is the polynomial of the checksum of a frame header.
	crc8Poly = 0x07
	// crc8Bits is the size of that checksum in bits.
	crc8Bits = 8
	// crc16Poly is the polynomial of the checksum of a frame.
	crc16Poly = 0x8005
	// crc16Bits is the size of that checksum in bits.
	crc16Bits = 16
)

// Encode returns the file.
//
// Returns:
//   - []byte: the file.
//   - []int: the offset in bytes of each frame.
func (f *File) Encode() ([]byte, []int) {
	blocks := append([]Block{{Type: metadata.TypeStreamInfo, Body: f.streamInfo()}}, f.Metadata...)
	file := []byte(magic)

	for i, block := range blocks {
		head := uint32(block.Type)<<typeShift | uint32(len(block.Body)) //nolint:gosec // Blocks stay below 16 MiB.
		if i == len(blocks)-1 {
			head |= lastBlock << typeShift
		}

		file = append(binary.BigEndian.AppendUint32(file, head), block.Body...)
	}

	starts := make([]int, 0, f.Samples/f.BlockSize+1)

	for first := 0; first < f.Samples; first += f.BlockSize {
		starts = append(starts, len(file))
		file = append(file, f.frame(first)...)
	}

	return file, starts
}

// frame encodes a frame.
//
// Parameters:
//   - first: the index of the frame's first sample.
//
// Returns:
//   - []byte: the frame.
func (f *File) frame(first int) []byte {
	size := min(f.BlockSize, f.Samples-first)
	frame := append([]byte(frameStart), byte((f.Channels-1)<<4|depthCode)) //nolint:gosec // See the Channels field.

	// The number is coded as UTF-8 codes a character.
	frame = utf8.AppendRune(frame, rune(first/f.BlockSize))          //nolint:gosec // See the Samples field.
	frame = binary.BigEndian.AppendUint16(frame, uint16(size-1))     //nolint:gosec // FLAC allows 16 bits.
	frame = append(frame, byte(checksum(frame, crc8Poly, crc8Bits))) //nolint:gosec // It has 8 bits.

	for channel := range f.Channels {
		if f.Sample == nil {
			frame = append(frame, silentSubframe...)

			continue
		}

		frame = append(frame, verbatim)

		for at := range size {
			sample := f.Sample(first+at, channel)

			frame = binary.BigEndian.AppendUint16(frame, uint16(sample)) //nolint:gosec // The bits of the sample.
		}
	}

	return binary.BigEndian.AppendUint16(frame, checksum(frame, crc16Poly, crc16Bits))
}

// streamInfo returns the body of the STREAMINFO block, which leaves the frame sizes and the MD5 unset.
//
// Returns:
//   - []byte: the body.
func (f *File) streamInfo() []byte {
	const (
		frameSizes = 6
		md5Size    = 16
	)

	var info []byte

	info = binary.BigEndian.AppendUint16(info, uint16(f.BlockSize)) //nolint:gosec // FLAC allows 16 bits.
	info = binary.BigEndian.AppendUint16(info, uint16(f.BlockSize)) //nolint:gosec // FLAC allows 16 bits.
	info = append(info, make([]byte, frameSizes)...)

	packed := uint64(f.Rate)<<44 | uint64(f.Channels-1)<<41 | //nolint:gosec // None of them is negative.
		uint64(depth-1)<<36 | uint64(f.Samples) //nolint:gosec // It is never negative.

	info = binary.BigEndian.AppendUint64(info, packed)

	return append(info, make([]byte, md5Size)...)
}

// SeekTable returns a seek table block.
//
// Parameters:
//   - points: the seek points.
//
// Returns:
//   - Block: the block.
func SeekTable(points ...metadata.SeekPoint) Block {
	var body []byte

	for _, point := range points {
		body = binary.BigEndian.AppendUint64(body, uint64(point.Sample))    //nolint:gosec // -1 is a placeholder.
		body = binary.BigEndian.AppendUint64(body, uint64(point.Offset))    //nolint:gosec // It is never negative.
		body = binary.BigEndian.AppendUint16(body, uint16(point.BlockSize)) //nolint:gosec // FLAC allows 16 bits.
	}

	return Block{Type: metadata.TypeSeekTable, Body: body}
}

// VorbisComment returns a Vorbis comment block.
//
// Parameters:
//   - fields: the fields, such as "TITLE=Angel".
//
// Returns:
//   - Block: the block.
func VorbisComment(fields ...string) Block {
	const vendor = "gofi"

	body := binary.LittleEndian.AppendUint32(nil, uint32(len(vendor)))

	body = append(body, vendor...)
	body = binary.LittleEndian.AppendUint32(body, uint32(len(fields))) //nolint:gosec // Tests have few fields.

	for _, field := range fields {
		body = binary.LittleEndian.AppendUint32(body, uint32(len(field))) //nolint:gosec // Fields are short.
		body = append(body, field...)
	}

	return Block{Type: metadata.TypeVorbisComment, Body: body}
}

// checksum returns the CRC of data, with the highest bit first and from an initial value of 0.
//
// Parameters:
//   - data: the bytes.
//   - poly: the polynomial, without its highest bit.
//   - bits: the size of the CRC in bits, from 8 to 16.
//
// Returns:
//   - uint16: the CRC.
func checksum(data []byte, poly uint16, bits int) uint16 {
	const byteBits = 8

	var crc uint16

	for _, value := range data {
		crc ^= uint16(value) << (bits - byteBits)

		for range byteBits {
			carry := crc>>(bits-1)&1 == 1

			crc <<= 1
			if carry {
				crc ^= poly
			}
		}
	}

	return crc & (1<<bits - 1)
}
