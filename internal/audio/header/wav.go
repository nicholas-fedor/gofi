// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"fmt"
)

// The WAV file header: a RIFF WAVE header, then chunks, one of which is the fmt chunk.
const (
	// riffMagic starts a RIFF file.
	riffMagic = "RIFF"
	// riffFormAt is the offset of the form type in a RIFF header.
	riffFormAt = 8
	// waveMagic is the form type of a WAV file.
	waveMagic = "WAVE"
	// fmtChunk is the ID of the chunk that describes the samples.
	fmtChunk = "fmt "
	// chunkHeaderSize is the size of a chunk's ID and 32-bit size.
	chunkHeaderSize = 8
	// chunkSizeAt is the offset of the size in a chunk header.
	chunkSizeAt = 4
	// chunkAlign is the alignment of chunks, which an odd-sized chunk is padded to.
	chunkAlign = 2
	// maxChunks is the most chunks read before the fmt chunk, which a WAV file puts first or
	// after a few short ones such as JUNK.
	maxChunks = 32
	// fmtSize is the size of a plain fmt chunk.
	fmtSize = 16
	// fmtExtensibleSize is the size of a WAVE_FORMAT_EXTENSIBLE fmt chunk.
	fmtExtensibleSize = 40
	// fmtRateAt is the offset of the 32-bit sample rate in a fmt chunk.
	fmtRateAt = 4
	// fmtBitsAt is the offset of the 16-bit container size of a sample in a fmt chunk.
	fmtBitsAt = 14
	// fmtValidBitsAt is the offset of the 16-bit count of a sample's valid bits in a
	// WAVE_FORMAT_EXTENSIBLE fmt chunk.
	fmtValidBitsAt = 18
	// fmtSubFormatAt is the offset of the sub-format GUID in a WAVE_FORMAT_EXTENSIBLE fmt chunk,
	// whose first two bytes are the format tag.
	fmtSubFormatAt = 24
)

// WAV format tags.
const (
	// formatPCM is integer PCM.
	formatPCM = 1
	// formatFloat is IEEE floating point PCM.
	formatFloat = 3
	// formatExtensible means the sub-format GUID gives the format tag.
	formatExtensible = 0xfffe
)

// wav finds the fmt chunk of a WAV file.
//
// Parameters:
//   - off: the offset of the first chunk, which follows the RIFF WAVE header.
//
// Returns:
//   - Info: the codec and sample rate, and the bit depth of PCM.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) wav(off int64) (Info, error) {
	for range maxChunks {
		head, err := s.read(off, chunkHeaderSize)
		if err != nil {
			return Info{}, err
		}

		size := int64(binary.LittleEndian.Uint32(head[chunkSizeAt:]))

		if has(head, 0, fmtChunk) {
			return s.wavFormat(off+chunkHeaderSize, size)
		}

		off += chunkHeaderSize + size + size%chunkAlign
	}

	return Info{}, fmt.Errorf("%w: no fmt chunk in the first %d WAV chunks", ErrUnrecognized, maxChunks)
}

// wavFormat reads a fmt chunk. When the chunk gives a count of a sample's valid bits, that count
// is the bit depth. Otherwise the bit depth is the size of the sample's container. Formats other
// than PCM, such as ADPCM, have no bit depth.
//
// Parameters:
//   - off: the offset of the chunk's body.
//   - size: the size of the chunk's body.
//
// Returns:
//   - Info: the codec and sample rate, and the bit depth of PCM.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) wavFormat(off, size int64) (Info, error) {
	if size < fmtSize {
		return Info{}, fmt.Errorf("%w: WAV fmt chunk is too short", ErrUnrecognized)
	}

	body, err := s.read(off, int(min(size, fmtExtensibleSize)))
	if err != nil {
		return Info{}, err
	}

	tag := binary.LittleEndian.Uint16(body)
	bits := binary.LittleEndian.Uint16(body[fmtBitsAt:])

	if tag == formatExtensible && len(body) == fmtExtensibleSize {
		tag = binary.LittleEndian.Uint16(body[fmtSubFormatAt:])

		if valid := binary.LittleEndian.Uint16(body[fmtValidBitsAt:]); valid != 0 {
			bits = valid
		}
	}

	rate := binary.LittleEndian.Uint32(body[fmtRateAt:])
	if rate == 0 {
		return Info{}, fmt.Errorf("%w: WAV file has no sample rate", ErrUnrecognized)
	}

	info := Info{Codec: codecWAV, BitDepth: 0, SampleRate: int(rate), InputRate: 0, Samples: 0}

	if tag == formatPCM || tag == formatFloat {
		info.BitDepth = int(bits)
	}

	return info, nil
}
