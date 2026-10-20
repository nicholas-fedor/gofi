// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"fmt"
)

// frame is what an MPEG audio frame header says about its frame.
type frame struct {
	// rate is the sample rate.
	rate int
	// size is the length of the whole frame in bytes, header included.
	size int
}

// MPEG audio frame headers. A header is 32 bits: an 11-bit sync word, then the version, layer,
// protection bit, bitrate index, sample rate index, padding bit, and fields the probe ignores.
// The headers encoders put in an MP3 stream's first frame to say how long the stream is.
const (
	// xingMagic starts the Xing header of a variable bitrate stream.
	xingMagic = "Xing"
	// infoMagic starts the same header in a constant bitrate stream.
	infoMagic = "Info"
	// xingFlagsAt is where the flags follow the magic, which say which fields follow them.
	xingFlagsAt = 4
	// xingHasFrames is the flag of the frame count, which comes first after the flags.
	xingHasFrames = 1
	// xingCountAt is where the frame count is, when the flags say it is there.
	xingCountAt = 8
	// vbriMagic starts a VBRI header, which Fraunhofer encoders write.
	vbriMagic = "VBRI"
	// vbriAt is where a VBRI header starts: 32 bytes past the frame header, whatever the
	// frame's side information.
	vbriAt = frameHeaderSize + 32
	// vbriCountAt is where the frame count is in a VBRI header: past its magic, version, delay,
	// quality and byte count.
	vbriCountAt = 14
)

const (
	// mp3Window is how much of the file is searched for the first frame. Encoders put it right
	// after the ID3v2 tag, but some leave a little junk before it.
	mp3Window = 4 << 10
	// frameHeaderSize is the size of a frame header.
	frameHeaderSize = 4
	// syncShift moves the sync word to the bottom of a header.
	syncShift = 21
	// syncWord is the sync word, eleven set bits.
	syncWord = 0x7ff
	// versionShift moves the version to the bottom of a header.
	versionShift = 19
	// layerShift moves the layer to the bottom of a header.
	layerShift = 17
	// bitrateShift moves the bitrate index to the bottom of a header.
	bitrateShift = 12
	// rateShift moves the sample rate index to the bottom of a header.
	rateShift = 10
	// paddingShift moves the padding bit to the bottom of a header.
	paddingShift = 9
	// twoBits selects a two-bit field.
	twoBits = 0x3
	// fourBits selects a four-bit field.
	fourBits = 0xf
	// emphasisReserved is the emphasis value no valid header has, in the last two bits.
	emphasisReserved = 2
	// layer3 is the layer field of layer III.
	layer3 = 1
	// mpeg1 is the version field of MPEG-1.
	mpeg1 = 3
	// mpeg2 is the version field of MPEG-2.
	mpeg2 = 2
	// mpeg25 is the version field of MPEG-2.5.
	mpeg25 = 0
	// versionReserved is the version field no valid header has.
	versionReserved = 1
	// bitrateFree is the bitrate index of a free-format stream, whose frame length the header
	// does not give.
	bitrateFree = 0
	// bitrateBad is the bitrate index no valid header has.
	bitrateBad = 0xf
	// rateReserved is the sample rate index no valid header has.
	rateReserved = 3
	// mpeg1Slots is the number of bytes per kbit/s of bitrate, per Hz of sample rate, in an
	// MPEG-1 layer III frame of 1,152 samples, times 1,000.
	mpeg1Slots = 144_000
	// mpeg2Slots is the same for an MPEG-2 or MPEG-2.5 layer III frame, which holds 576 samples.
	mpeg2Slots = 72_000
)

// mp3 finds the first MPEG audio layer III frame in the window after off, and takes it for a
// frame only when the frame after it starts where its length says. Audio data often holds the
// sync word by chance, so a single header proves nothing.
//
// Parameters:
//   - off: the offset of the audio stream, past any ID3v2 tag.
//
// Returns:
//   - Info: the codec and sample rate. MP3 has no bit depth.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) mp3(off int64) (Info, error) {
	window, err := s.readUpTo(off, min(mp3Window, s.left))
	if err != nil {
		return Info{}, err
	}

	for at := 0; at+frameHeaderSize <= len(window); at++ {
		first, ok := parseFrame(window[at:])
		if !ok {
			continue
		}

		next := at + first.size

		// A frame that fills the rest of the window is taken alone only at the very start.
		if next+frameHeaderSize > len(window) {
			if at == 0 {
				return mp3Info(first, window[at:]), nil
			}

			continue
		}

		second, ok := parseFrame(window[next:])
		if ok && second.rate == first.rate {
			return mp3Info(first, window[at:next]), nil
		}
	}

	return Info{}, fmt.Errorf("%w: no MPEG audio frame found", ErrUnrecognized)
}

// parseFrame reads the layer III frame header at the start of b.
//
// Parameters:
//   - b: at least [frameHeaderSize] bytes.
//
// Returns:
//   - frame: the frame's sample rate and length.
//   - bool: false when b does not start with a layer III frame header the probe can measure.
func parseFrame(b []byte) (frame, bool) {
	head := binary.BigEndian.Uint32(b)

	version := head >> versionShift & twoBits
	bitrate := head >> bitrateShift & fourBits
	rate := head >> rateShift & twoBits

	switch {
	case head>>syncShift != syncWord,
		version == versionReserved,
		head>>layerShift&twoBits != layer3,
		bitrate == bitrateFree, bitrate == bitrateBad,
		rate == rateReserved,
		head&twoBits == emphasisReserved:
		return frame{rate: 0, size: 0}, false
	default:
	}

	hz := sampleRate(version, rate)

	slots := mpeg2Slots
	if version == mpeg1 {
		slots = mpeg1Slots
	}

	size := slots*kbps(version, bitrate)/hz + int(head>>paddingShift&1)

	return frame{rate: hz, size: size}, true
}

// sampleRate returns the sample rate of a frame header.
//
// Parameters:
//   - version: the version field, other than [versionReserved].
//   - index: the sample rate index, below [rateReserved].
//
// Returns:
//   - int: the sample rate in Hz.
func sampleRate(version, index uint32) int {
	// MPEG-2 halves the MPEG-1 rates and MPEG-2.5 quarters them.
	return [...][3]int{
		mpeg1:  {44_100, 48_000, 32_000},
		mpeg2:  {22_050, 24_000, 16_000},
		mpeg25: {11_025, 12_000, 8_000},
	}[version][index]
}

// kbps returns the bitrate of a layer III frame header.
//
// Parameters:
//   - version: the version field.
//   - index: the bitrate index, from 1 to 14.
//
// Returns:
//   - int: the bitrate in kbit/s.
func kbps(version, index uint32) int {
	if version == mpeg1 {
		return [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[index]
	}

	return [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[index]
}

// mp3Info returns the format of an MP3 stream whose first frame is first.
//
// Parameters:
//   - first: the first frame.
//   - data: the first frame's bytes, as far as the window holds them.
//
// Returns:
//   - Info: the codec, the sample rate and, when the first frame counts the frames, the
//     samples.
func mp3Info(first frame, data []byte) Info {
	return Info{Codec: codecMP3, BitDepth: 0, SampleRate: first.rate, InputRate: 0, Samples: mp3Samples(data)}
}

// mp3Samples returns how many samples a channel an MP3 stream holds, when its first frame is a
// Xing, Info or VBRI header that counts the stream's frames. Encoders write one even for a
// constant bitrate, so a stream's length rarely needs every frame read.
//
// Parameters:
//   - data: the first frame's bytes.
//
// Returns:
//   - int64: the samples, or 0 when the frame counts none.
func mp3Samples(data []byte) int64 {
	parsed, ok := ParseMPEGFrame(data)
	if !ok {
		return 0
	}

	var frames uint32

	switch at := parsed.InfoAt; {
	case has(data, at, xingMagic) || has(data, at, infoMagic):
		if len(data) < at+xingCountAt+4 || binary.BigEndian.Uint32(data[at+xingFlagsAt:])&xingHasFrames == 0 {
			return 0
		}

		frames = binary.BigEndian.Uint32(data[at+xingCountAt:])
	case has(data, vbriAt, vbriMagic) && len(data) >= vbriAt+vbriCountAt+4:
		frames = binary.BigEndian.Uint32(data[vbriAt+vbriCountAt:])
	default:
		return 0
	}

	return int64(frames) * int64(parsed.Samples)
}
