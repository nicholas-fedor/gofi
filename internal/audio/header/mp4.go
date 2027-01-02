// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/nicholas-fedor/gofi/internal/audio/mp4"
)

// stsdHeaderSize is the size of a sample description's version, flags, and entry count, which come before
// its first sample entry.
const stsdHeaderSize = 8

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

	for pos := moov.Start; pos < moov.End; {
		trak, err := s.box(pos, moov.End)
		if err != nil {
			return Info{}, err
		}

		pos = trak.End

		if trak.Type != "trak" {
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
func (s *source) track(trak mp4.Box) (Info, error) {
	stsd := trak

	for _, typ := range []string{"mdia", "minf", "stbl", "stsd"} {
		var err error

		stsd, err = s.child(stsd.Start, stsd.End, typ)
		if err != nil {
			return Info{}, err
		}
	}

	entry, err := s.box(stsd.Start+stsdHeaderSize, stsd.End)
	if err != nil {
		return Info{}, err
	}

	if entry.Type != alacType && entry.Type != mp4aType {
		return Info{}, errNotAudio
	}

	fields, err := s.read(entry.Start, entrySize)
	if err != nil {
		return Info{}, err
	}

	version := binary.BigEndian.Uint16(fields[entryVersionAt:])

	if entry.Type == mp4aType {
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
func (s *source) alac(entry mp4.Box, version uint16) (Info, error) {
	info := Info{Codec: codecALAC, BitDepth: 0, SampleRate: 0, InputRate: 0, Samples: 0}

	children := entry.Start + entrySize

	switch version {
	case soundV0:
	case soundV1:
		children += entryV1Extra
	case soundV2:
		children += entryV2Extra
	default:
		return info, nil
	}

	config, err := s.child(children, entry.End, alacType)

	switch {
	case errors.Is(err, ErrUnrecognized):
		return info, nil
	case err != nil:
		return Info{}, err
	case config.Size() < alacConfigSize:
		return info, nil
	default:
	}

	body, err := s.read(config.Start, alacConfigSize)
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
//   - mp4.Box: the box.
//   - error: [ErrUnrecognized] when there is none, or the read failure.
func (s *source) child(start, end int64, typ string) (mp4.Box, error) {
	for pos := start; pos < end; {
		found, err := s.box(pos, end)
		if err != nil {
			return mp4.Box{}, err
		}

		if found.Type == typ {
			return found, nil
		}

		pos = found.End
	}

	return mp4.Box{}, fmt.Errorf("%w: no %s box", ErrUnrecognized, typ)
}

// box reads the header of the box at pos.
//
// Parameters:
//   - pos: the offset of the box.
//   - end: the offset of the first byte after its parent, which the box must not pass.
//
// Returns:
//   - mp4.Box: the box.
//   - error: [ErrUnrecognized] for a box past the probe's budget or too large or small for its
//     header, or the read failure.
func (s *source) box(pos, end int64) (mp4.Box, error) {
	if s.boxes == 0 {
		return mp4.Box{}, fmt.Errorf("%w: more than %d MP4 boxes", ErrUnrecognized, maxBoxes)
	}

	s.boxes--

	head, err := s.readUpTo(pos, mp4.HeaderSize)
	if err != nil {
		return mp4.Box{}, err
	}

	found, ok := mp4.ParseBox(head, pos, end)
	if !ok {
		return mp4.Box{}, fmt.Errorf("%w: malformed MP4 box at %d", ErrUnrecognized, pos)
	}

	return found, nil
}
