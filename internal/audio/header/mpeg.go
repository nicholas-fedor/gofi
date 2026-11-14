// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import "encoding/binary"

// MPEGFrame is what an MPEG audio layer III frame header says about its frame, for code that
// walks an MP3 stream frame by frame, such as a seek that starts partway through a file.
type MPEGFrame struct {
	// SampleRate is the sample rate in Hz.
	SampleRate int
	// Size is the length of the whole frame in bytes, header included.
	Size int
	// Kbps is the bitrate in kbit/s.
	Kbps int
	// Samples is how many samples the frame decodes to: 1,152 for MPEG-1, 576 otherwise.
	Samples int
	// InfoAt is the offset from the start of the frame of what follows its side information,
	// where an encoder puts a Xing or Info header in the first frame.
	InfoAt int
}

// Xing is what a Xing or Info header in an MP3 stream's first frame says about the stream.
type Xing struct {
	// TOC is the table of contents: for each percent of the stream's length, the share of the
	// stream in 256ths where it starts. It is nil when the header has none.
	TOC []byte
	// Frames is how many frames the stream holds, or 0 when the header does not say.
	Frames uint32
	// Size is the size of the stream in bytes, or 0 when the header does not say.
	Size uint32
}

// Layer III frame layout beyond the sample rate and frame length a header gives.
const (
	// mpeg1Samples is how many samples an MPEG-1 layer III frame holds.
	mpeg1Samples = 1152
	// mpeg2Samples is how many samples an MPEG-2 or MPEG-2.5 layer III frame holds.
	mpeg2Samples = 576
	// modeShift moves the channel mode to the bottom of a header.
	modeShift = 6
	// modeMono is the channel mode of a single channel.
	modeMono = 3
	// protectionShift moves the protection bit to the bottom of a header. A clear bit means a
	// 16-bit CRC follows the header.
	protectionShift = 16
	// crcSize is the size of the CRC that follows a protected header.
	crcSize = 2
	// sideMPEG1Stereo is the side information size of an MPEG-1 frame of two channels.
	sideMPEG1Stereo = 32
	// sideMPEG1Mono is the side information size of an MPEG-1 frame of one channel.
	sideMPEG1Mono = 17
	// sideMPEG2Stereo is the side information size of an MPEG-2 frame of two channels.
	sideMPEG2Stereo = 17
	// sideMPEG2Mono is the side information size of an MPEG-2 frame of one channel.
	sideMPEG2Mono = 9
	// mpeg1BeginShift moves the 9-bit main_data_begin at the start of an MPEG-1 frame's side
	// information to the bottom of the side information's first 16 bits.
	mpeg1BeginShift = 7
	// mpeg2BeginShift does the same for the 8-bit main_data_begin of an MPEG-2 frame.
	mpeg2BeginShift = 8
	// beginSize is how many bytes of side information hold main_data_begin.
	beginSize = 2
)

// The Xing header an encoder puts in a stream's first frame, or the Info header of the same
// layout in a constant bitrate stream. Its flags say which fields follow them, in this order:
// the frame count, the stream size and the table of contents.
const (
	// xingMagic starts the Xing header of a variable bitrate stream.
	xingMagic = "Xing"
	// infoMagic starts the same header in a constant bitrate stream.
	infoMagic = "Info"
	// xingFieldSize is the size of the magic, the flags and each count.
	xingFieldSize = 4
	// xingHasFrames flags the frame count.
	xingHasFrames = 0x1
	// xingHasSize flags the stream size.
	xingHasSize = 0x2
	// xingHasTOC flags the table of contents.
	xingHasTOC = 0x4
	// xingTOCSize is the number of entries in the table of contents, one per percent.
	xingTOCSize = 100
)

// ParseMPEGFrame reads the layer III frame header at the start of head. A header alone proves
// nothing, since audio data often holds the sync word by chance. So a caller that searches for
// frames checks that the next frame starts where this one's size says.
//
// Parameters:
//   - head: the bytes, of which the first four are read.
//
// Returns:
//   - MPEGFrame: the frame.
//   - bool: false when head does not start with a layer III frame header whose length the header
//     gives.
func ParseMPEGFrame(head []byte) (MPEGFrame, bool) {
	if len(head) < frameHeaderSize {
		return MPEGFrame{SampleRate: 0, Size: 0, Kbps: 0, Samples: 0, InfoAt: 0}, false
	}

	measured, ok := parseFrame(head)
	if !ok {
		return MPEGFrame{SampleRate: 0, Size: 0, Kbps: 0, Samples: 0, InfoAt: 0}, false
	}

	word := binary.BigEndian.Uint32(head)
	version := word >> versionShift & twoBits
	mono := word>>modeShift&twoBits == modeMono

	samples, side := mpeg2Samples, sideMPEG2Stereo

	switch {
	case version == mpeg1 && mono:
		samples, side = mpeg1Samples, sideMPEG1Mono
	case version == mpeg1:
		samples, side = mpeg1Samples, sideMPEG1Stereo
	case mono:
		side = sideMPEG2Mono
	default:
	}

	infoAt := frameHeaderSize + side
	if word>>protectionShift&1 == 0 {
		infoAt += crcSize
	}

	return MPEGFrame{
		SampleRate: measured.rate, Size: measured.size, Kbps: kbps(version, word>>bitrateShift&fourBits),
		Samples: samples, InfoAt: infoAt,
	}, true
}

// FindMPEGFrame finds the first layer III frame in window that the header after it confirms: the
// next frame starts where the first one's size says, at the same sample rate and frame length in
// samples. Audio data often holds the sync word by chance, so a header alone proves nothing. When
// like is given, only frames that match it count. The search stops at the first frame whose next
// header lies past the window's end, since a longer window may confirm it.
//
// Parameters:
//   - window: the bytes to search.
//   - like: the frame the found one must match, such as a file's first frame, or nil.
//
// Returns:
//   - int: the confirmed frame's offset. Without one, where a search of a longer window starts
//     again: the first frame the window cannot confirm, or else the last offsets too short to
//     hold a header.
//   - MPEGFrame: the frame at that offset, or the zero MPEGFrame when there is none.
//   - bool: whether the header after the frame confirmed it.
func FindMPEGFrame(window []byte, like *MPEGFrame) (int, MPEGFrame, bool) {
	for at := 0; at+frameHeaderSize <= len(window); at++ {
		first, ok := ParseMPEGFrame(window[at:])
		if !ok || (like != nil && !first.sameStream(like)) {
			continue
		}

		next := at + first.Size
		if next+frameHeaderSize > len(window) {
			return at, first, false
		}

		second, ok := ParseMPEGFrame(window[next:])
		if ok && second.sameStream(&first) {
			return at, first, true
		}
	}

	// A header needs all its bytes, so the last few offsets are looked at again in a longer window.
	tail := max(0, len(window)-frameHeaderSize+1)

	return tail, MPEGFrame{SampleRate: 0, Size: 0, Kbps: 0, Samples: 0, InfoAt: 0}, false
}

// MissingReservoir counts the frames at the start of data whose audio data begins before data,
// as at the start of a stream joined partway through. Each frame's side information says how
// many bytes before the frame its audio data begins (main_data_begin), in the audio data of
// the frames before it. A decoder that starts at data has only the frames from data's start.
// So a frame decodes whole only once the frames before it in data hold that many bytes, and
// every frame after it does too.
//
// Parameters:
//   - data: the bytes of an MPEG audio stream from the start of a layer III frame.
//
// Returns:
//   - int: how many frames come before the first frame whose audio data is all in data.
//   - bool: false when data ends before that frame, or a frame of another stream or no frame
//     breaks the chain of frames first.
func MissingReservoir(data []byte) (int, bool) {
	first, ok := ParseMPEGFrame(data)
	if !ok {
		return 0, false
	}

	held := 0

	for count, at := 0, 0; at < len(data); count++ {
		frame, ok := ParseMPEGFrame(data[at:])
		if !ok || !frame.sameStream(&first) {
			return 0, false
		}

		begin, ok := frame.mainDataBegin(data[at:])
		if !ok {
			return 0, false
		}

		if begin <= held {
			return count, true
		}

		held += frame.Size - frame.InfoAt
		at += frame.Size
	}

	return 0, false
}

// Xing reads the Xing or Info header that the frame holds when it is a stream's first frame.
//
// Parameters:
//   - data: the frame's bytes onward, from its header.
//
// Returns:
//   - Xing: what the header says, with the fields it does not give at their zero values.
//   - bool: false when the frame holds no such header, or when data ends before a count the
//     flags name.
func (f *MPEGFrame) Xing(data []byte) (Xing, bool) {
	none := Xing{TOC: nil, Frames: 0, Size: 0}

	if !has(data, f.InfoAt, xingMagic) && !has(data, f.InfoAt, infoMagic) {
		return none, false
	}

	fields := data[f.InfoAt+xingFieldSize:]
	if len(fields) < xingFieldSize {
		return none, false
	}

	flags := binary.BigEndian.Uint32(fields)

	fields = fields[xingFieldSize:]

	info := none

	for _, flag := range []uint32{xingHasFrames, xingHasSize} {
		if flags&flag == 0 {
			continue
		}

		if len(fields) < xingFieldSize {
			return none, false
		}

		if flag == xingHasFrames {
			info.Frames = binary.BigEndian.Uint32(fields)
		} else {
			info.Size = binary.BigEndian.Uint32(fields)
		}

		fields = fields[xingFieldSize:]
	}

	if flags&xingHasTOC != 0 && len(fields) >= xingTOCSize {
		info.TOC = fields[:xingTOCSize]
	}

	return info, true
}

// mainDataBegin reads how many bytes before the frame its audio data begins, which the first
// 9 bits of an MPEG-1 frame's side information give and the first 8 bits of an MPEG-2 one's.
//
// Parameters:
//   - data: the frame's bytes onward, from its header.
//
// Returns:
//   - int: the byte count.
//   - bool: false when data ends before the side information does.
func (f *MPEGFrame) mainDataBegin(data []byte) (int, bool) {
	side := frameHeaderSize
	if binary.BigEndian.Uint32(data)>>protectionShift&1 == 0 {
		side += crcSize
	}

	if len(data) < side+beginSize {
		return 0, false
	}

	bits := binary.BigEndian.Uint16(data[side:])
	if f.Samples == mpeg1Samples {
		return int(bits >> mpeg1BeginShift), true
	}

	return int(bits >> mpeg2BeginShift), true
}

// sameStream reports whether two frames belong to the same stream: the same sample rate and the
// same frame length in samples.
//
// Parameters:
//   - other: the other frame.
//
// Returns:
//   - bool: whether they match.
func (f *MPEGFrame) sameStream(other *MPEGFrame) bool {
	return f.SampleRate == other.SampleRate && f.Samples == other.Samples
}
