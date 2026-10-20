// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"fmt"
)

// The first Ogg page, which holds only the codec's identification header.
const (
	// oggMagic starts an Ogg page.
	oggMagic = "OggS"
	// oggPageHeaderSize is the size of a page header before its segment table.
	oggPageHeaderSize = 27
	// oggVersionAt is the offset of the stream structure version, which is 0.
	oggVersionAt = 4
	// oggSegmentsAt is the offset of the number of entries in the segment table.
	oggSegmentsAt = 26
	// oggLastLacing is the lacing value of a segment that a packet continues past.
	oggLastLacing = 255
	// identSize is how much of the first packet is read: all of a Vorbis identification header,
	// and more than an Opus one.
	identSize = 30
)

// Vorbis and Opus identification headers.
const (
	// vorbisMagic starts a Vorbis identification header: the packet type, then "vorbis".
	vorbisMagic = "\x01vorbis"
	// vorbisSize is how much of the identification header the probe reads.
	vorbisSize = 16
	// vorbisVersionAt is the offset of the Vorbis version, which is 0.
	vorbisVersionAt = 7
	// vorbisRateAt is the offset of the 32-bit sample rate.
	vorbisRateAt = 12
	// opusMagic starts an Opus identification header.
	opusMagic = "OpusHead"
	// opusSize is the size of an Opus identification header for one or two channels.
	opusSize = 19
	// opusVersionAt is the offset of the version, whose top four bits are the major version.
	opusVersionAt = 8
	// opusMajorShift moves the major version to the bottom of the version byte.
	opusMajorShift = 4
	// opusInputRateAt is the offset of the 32-bit sample rate of the input before encoding.
	opusInputRateAt = 12
	// opusRate is the sample rate every Opus stream decodes to.
	opusRate = 48_000
)

// ogg reads the identification header in the first page of an Ogg stream.
//
// Parameters:
//   - off: the offset of the first page.
//
// Returns:
//   - Info: the codec and sample rate, and the input rate of Opus.
//   - error: [ErrUnrecognized] for a codec other than Vorbis or Opus, or the read failure.
func (s *source) ogg(off int64) (Info, error) {
	page, err := s.read(off, oggPageHeaderSize)
	if err != nil {
		return Info{}, err
	}

	if page[oggVersionAt] != 0 {
		return Info{}, fmt.Errorf("%w: Ogg page version %d", ErrUnrecognized, page[oggVersionAt])
	}

	segments := int(page[oggSegmentsAt])

	table, err := s.read(off+oggPageHeaderSize, segments)
	if err != nil {
		return Info{}, err
	}

	// The first packet is the segments up to and including the first one shorter than 255.
	var length int

	for _, lacing := range table {
		length += int(lacing)

		if lacing < oggLastLacing {
			break
		}
	}

	packet, err := s.read(off+oggPageHeaderSize+int64(segments), min(length, identSize))
	if err != nil {
		return Info{}, err
	}

	switch {
	case has(packet, 0, vorbisMagic):
		return vorbisIdent(packet)
	case has(packet, 0, opusMagic):
		return opusHead(packet)
	default:
		return Info{}, fmt.Errorf("%w: Ogg stream is neither Vorbis nor Opus", ErrUnrecognized)
	}
}

// vorbisIdent reads a Vorbis identification header.
//
// Parameters:
//   - packet: the start of the header.
//
// Returns:
//   - Info: the codec and sample rate. Vorbis has no bit depth.
//   - error: [ErrUnrecognized].
func vorbisIdent(packet []byte) (Info, error) {
	if len(packet) < vorbisSize || binary.LittleEndian.Uint32(packet[vorbisVersionAt:]) != 0 {
		return Info{}, fmt.Errorf("%w: invalid Vorbis identification header", ErrUnrecognized)
	}

	rate := binary.LittleEndian.Uint32(packet[vorbisRateAt:])
	if rate == 0 {
		return Info{}, fmt.Errorf("%w: Vorbis stream has no sample rate", ErrUnrecognized)
	}

	return Info{Codec: codecVorbis, BitDepth: 0, SampleRate: int(rate), InputRate: 0, Samples: 0}, nil
}

// opusHead reads an Opus identification header. Opus decodes to 48 kHz whatever its input was,
// so that is the sample rate. The input rate is only a note of what was encoded, and an
// implausible one is dropped.
//
// Parameters:
//   - packet: the start of the header.
//
// Returns:
//   - Info: the codec, the 48 kHz sample rate, and the input rate when the header gives one.
//   - error: [ErrUnrecognized] for a short header or a major version other than 0.
func opusHead(packet []byte) (Info, error) {
	if len(packet) < opusSize || packet[opusVersionAt]>>opusMajorShift != 0 {
		return Info{}, fmt.Errorf("%w: invalid Opus identification header", ErrUnrecognized)
	}

	input := int(binary.LittleEndian.Uint32(packet[opusInputRateAt:]))
	if input < 0 || input > maxSampleRate {
		input = 0
	}

	return Info{Codec: codecOpus, BitDepth: 0, SampleRate: opusRate, InputRate: input, Samples: 0}, nil
}
