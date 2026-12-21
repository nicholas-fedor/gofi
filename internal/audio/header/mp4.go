// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// box is one MP4 box, with its type and where its body lies in the file.
type box struct {
	// typ is the four-character box type.
	typ string
	// start is the offset of the body, which follows the header.
	start int64
	// end is the offset of the first byte after the box.
	end int64
}

// MP4 boxes. Each starts with a 32-bit size and a four-character type. A size of 1 means a
// 64-bit size follows the type, and a size of 0 means the box runs to the end of its parent.
const (
	// ftypType is the type of the box an MP4 file starts with.
	ftypType = "ftyp"
	// boxTypeAt is the offset of the type in a box header.
	boxTypeAt = 4
	// boxHeaderSize is the size of a box header without a 64-bit size.
	boxHeaderSize = 8
	// largeSizeSize is the size of the 64-bit size that follows the type when the size is 1.
	largeSizeSize = 8
	// sizeLarge is the size field of a box with a 64-bit size.
	sizeLarge = 1
	// sizeToEnd is the size field of a box that runs to the end of its parent.
	sizeToEnd = 0
	// stsdHeaderSize is the version, flags, and entry count before the first sample entry.
	stsdHeaderSize = 8
)

// Audio sample entries. Those are the boxes in a sample description that name a track's codec.
const (
	// alacType is the sample entry type of ALAC, and the type of the box that holds its
	// configuration.
	alacType = "alac"
	// mp4aType is the sample entry type of MPEG-4 audio, which in an M4A file is AAC.
	mp4aType = "mp4a"
	// entrySize is the size of an audio sample entry's fields, version 0.
	entrySize = 28
	// entryVersionAt is the offset of the QuickTime sound description version.
	entryVersionAt = 8
	// entryRateAt is the offset of the sample rate, a 16.16 fixed-point number.
	entryRateAt = 24
	// fixedPointShift moves the integer part of a 16.16 fixed-point number to the bottom.
	fixedPointShift = 16
	// entryV1Extra is the size of the fields a version 1 sound description adds.
	entryV1Extra = 16
	// entryV2Extra is the size of the fields a version 2 sound description adds. Version 2 moves
	// the sample rate out of the 16.16 field.
	entryV2Extra = 36
	// soundV0 is the version of a plain audio sample entry.
	soundV0 = 0
	// soundV1 is the QuickTime sound description version that adds sample counts.
	soundV1 = 1
	// soundV2 is the QuickTime sound description version that moves the sample rate.
	soundV2 = 2
	// alacConfigSize is the size of an ALAC configuration box's body, which has the version and
	// flags and then the ALACSpecificConfig.
	alacConfigSize = 28
	// alacDepthAt is the offset of the 8-bit bit depth in the configuration box's body.
	alacDepthAt = 9
	// alacRateAt is the offset of the 32-bit sample rate in the configuration box's body.
	alacRateAt = 24
)

// errNotAudio is returned for a track without an audio sample entry the probe reads, such as a
// cover art or chapter track.
var errNotAudio = fmt.Errorf("%w: not an ALAC or AAC track", ErrUnrecognized)

// mp4 finds the first ALAC or AAC track of an MP4 file. The movie box is often at the end of the
// file, after the audio data. To reach it, the probe reads box headers and jumps over their bodies.
//
// Parameters:
//   - off: the offset of the first box.
//
// Returns:
//   - Info: the codec, and its bit depth and sample rate when the probe can read them.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) mp4(off int64) (Info, error) {
	moov, err := s.child(off, math.MaxInt64, "moov")
	if err != nil {
		return Info{}, err
	}

	for pos := moov.start; pos < moov.end; {
		trak, err := s.box(pos, moov.end)
		if err != nil {
			return Info{}, err
		}

		pos = trak.end

		if trak.typ != "trak" {
			continue
		}

		info, err := s.track(trak)
		if errors.Is(err, ErrUnrecognized) {
			continue
		}

		return info, err
	}

	return Info{}, fmt.Errorf("%w: no ALAC or AAC track", ErrUnrecognized)
}

// track reads the first sample entry of a track.
//
// Parameters:
//   - trak: the track box.
//
// Returns:
//   - Info: the format.
//   - error: [ErrUnrecognized] for a track without an audio sample entry the probe reads, such as a
//     cover art or chapter track, and for any other header the probe does not recognize, or the
//     read failure.
func (s *source) track(trak box) (Info, error) {
	stsd := trak

	for _, typ := range []string{"mdia", "minf", "stbl", "stsd"} {
		var err error

		stsd, err = s.child(stsd.start, stsd.end, typ)
		if err != nil {
			return Info{}, err
		}
	}

	entry, err := s.box(stsd.start+stsdHeaderSize, stsd.end)
	if err != nil {
		return Info{}, err
	}

	if entry.typ != alacType && entry.typ != mp4aType {
		return Info{}, errNotAudio
	}

	fields, err := s.read(entry.start, entrySize)
	if err != nil {
		return Info{}, err
	}

	version := binary.BigEndian.Uint16(fields[entryVersionAt:])

	if entry.typ == mp4aType {
		info := Info{Codec: codecAAC, BitDepth: 0, SampleRate: 0, InputRate: 0, Samples: 0}
		if version < soundV2 {
			info.SampleRate = int(binary.BigEndian.Uint32(fields[entryRateAt:]) >> fixedPointShift)
		}

		return info, nil
	}

	return s.alac(entry, version)
}

// alac reads an ALAC sample entry's configuration box. The bit depth and the sample rate both come
// from that box, because the entry's own 16.16 sample rate field cannot hold rates above 65,535 Hz.
// Without the box, the format has only the codec.
//
// Parameters:
//   - entry: the sample entry.
//   - version: the entry's sound description version.
//
// Returns:
//   - Info: the codec, with the bit depth and sample rate when the configuration box is there.
//   - error: the read failure.
func (s *source) alac(entry box, version uint16) (Info, error) {
	info := Info{Codec: codecALAC, BitDepth: 0, SampleRate: 0, InputRate: 0, Samples: 0}

	children := entry.start + entrySize

	switch version {
	case soundV0:
	case soundV1:
		children += entryV1Extra
	case soundV2:
		children += entryV2Extra
	default:
		return info, nil
	}

	config, err := s.child(children, entry.end, alacType)

	switch {
	case errors.Is(err, ErrUnrecognized):
		return info, nil
	case err != nil:
		return Info{}, err
	case config.end-config.start < alacConfigSize:
		return info, nil
	default:
	}

	body, err := s.read(config.start, alacConfigSize)
	if err != nil {
		return Info{}, err
	}

	info.BitDepth = int(body[alacDepthAt])
	info.SampleRate = int(binary.BigEndian.Uint32(body[alacRateAt:]))

	return info, nil
}

// child finds the first box of type typ among the boxes from start to end.
//
// Parameters:
//   - start: the offset of the first box.
//   - end: the offset of the first byte after the last box.
//   - typ: the box type to find.
//
// Returns:
//   - box: the box.
//   - error: [ErrUnrecognized] when there is none, or the read failure.
func (s *source) child(start, end int64, typ string) (box, error) {
	for pos := start; pos < end; {
		found, err := s.box(pos, end)
		if err != nil {
			return box{}, err
		}

		if found.typ == typ {
			return found, nil
		}

		pos = found.end
	}

	return box{}, fmt.Errorf("%w: no %s box", ErrUnrecognized, typ)
}

// box reads the header of the box at pos.
//
// Parameters:
//   - pos: the offset of the box.
//   - end: the offset of the first byte after its parent, which the box must not pass.
//
// Returns:
//   - box: the box.
//   - error: [ErrUnrecognized] for a box past the probe's budget or too large or small for its
//     header, or the read failure.
func (s *source) box(pos, end int64) (box, error) {
	if s.boxes == 0 {
		return box{}, fmt.Errorf("%w: more than %d MP4 boxes", ErrUnrecognized, maxBoxes)
	}

	s.boxes--

	head, err := s.read(pos, boxHeaderSize)
	if err != nil {
		return box{}, err
	}

	size, headSize := int64(binary.BigEndian.Uint32(head)), int64(boxHeaderSize)

	switch size {
	case sizeLarge:
		large, err := s.read(pos+boxHeaderSize, largeSizeSize)
		if err != nil {
			return box{}, err
		}

		size, headSize = int64(min(binary.BigEndian.Uint64(large), math.MaxInt64)), boxHeaderSize+largeSizeSize
	case sizeToEnd:
		size = end - pos
	default:
	}

	if size < headSize || size > end-pos {
		return box{}, fmt.Errorf("%w: MP4 box of %d bytes at %d", ErrUnrecognized, size, pos)
	}

	return box{typ: string(head[boxTypeAt:]), start: pos + headSize, end: pos + size}, nil
}
