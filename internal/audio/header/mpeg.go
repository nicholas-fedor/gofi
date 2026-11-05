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
