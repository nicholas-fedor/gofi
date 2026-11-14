// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseMPEGFrame covers what a frame walker reads from a header: the bitrate, samples per
// frame and where a Xing header goes. It covers MPEG-1 and MPEG-2, stereo and mono, with and
// without a CRC. It also covers the headers that are not layer III frames.
func TestParseMPEGFrame(t *testing.T) {
	t.Parallel()

	mono := frameHeader(mpeg1, 9, 0)
	mono[3] |= modeMono << modeShift

	protected := frameHeader(mpeg1, 9, 0)
	protected[1] &^= 1

	mpeg2Mono := frameHeader(mpeg2, 4, 0)
	mpeg2Mono[3] |= modeMono << modeShift

	// tests lists each header and the frame it describes.
	tests := []struct {
		// name names the case.
		name string
		// head is the frame header.
		head []byte
		// want is the frame.
		want MPEGFrame
		// ok is whether the header is a layer III frame.
		ok bool
	}{
		{
			name: "MPEG-1 stereo", head: frameHeader(mpeg1, 9, 0),
			want: MPEGFrame{SampleRate: 44_100, Size: 417, Kbps: 128, Samples: 1152, InfoAt: 36}, ok: true,
		},
		{
			name: "MPEG-1 mono", head: mono,
			want: MPEGFrame{SampleRate: 44_100, Size: 417, Kbps: 128, Samples: 1152, InfoAt: 21}, ok: true,
		},
		{
			name: "MPEG-1 with CRC", head: protected,
			want: MPEGFrame{SampleRate: 44_100, Size: 417, Kbps: 128, Samples: 1152, InfoAt: 38}, ok: true,
		},
		{
			name: "MPEG-2 stereo", head: frameHeader(mpeg2, 4, 0),
			want: MPEGFrame{SampleRate: 22_050, Size: 104, Kbps: 32, Samples: 576, InfoAt: 21}, ok: true,
		},
		{
			name: "MPEG-2 mono", head: mpeg2Mono,
			want: MPEGFrame{SampleRate: 22_050, Size: 104, Kbps: 32, Samples: 576, InfoAt: 13}, ok: true,
		},
		{name: "free format", head: frameHeader(mpeg1, 0, 0)},
		{name: "too short", head: []byte{0xff, 0xfb}},
		{name: "no sync", head: []byte{0, 0, 0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := ParseMPEGFrame(tt.head)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestFindMPEGFrame covers finding the first frame the next header confirms:
//   - frames from the window's start.
//   - a header by chance before the real frames, whose length points into nothing.
//   - a frame of another stream than the one asked for, passed over.
//   - a frame the window ends before confirming, where a longer window looks again.
//   - no frame, where the search looks again at the last offsets.
func TestFindMPEGFrame(t *testing.T) {
	t.Parallel()

	cd := frameHeader(mpeg1, 9, 0)
	low := frameHeader(mpeg2, 4, 0)
	stream := frames(cd, 417, 3)
	fake := append(slices.Clone(cd), make([]byte, 6)...)

	like, ok := ParseMPEGFrame(cd)
	require.True(t, ok)

	tests := []struct {
		like   *MPEGFrame
		name   string
		window []byte
		at     int
		size   int
		found  bool
	}{
		{name: "from the start", window: stream, at: 0, size: 417, found: true},
		{name: "false sync", window: append(slices.Clone(fake), stream...), at: len(fake), size: 417, found: true},
		{
			name: "another stream", window: append(frames(low, 144, 3), stream...), like: &like,
			at: 3 * 144, size: 417, found: true,
		},
		{name: "unconfirmed", window: stream[:420], at: 0, size: 417, found: false},
		{name: "none", window: make([]byte, 100), at: 97, size: 0, found: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			at, frame, found := FindMPEGFrame(tt.window, tt.like)
			assert.Equal(t, tt.at, at)
			assert.Equal(t, tt.size, frame.Size)
			assert.Equal(t, tt.found, found)
		})
	}
}

// TestMissingReservoir covers counting the frames at the start of a stream joined partway
// through whose audio data begins in bytes before the join:
//   - a first frame that needs no earlier bytes.
//   - a first frame that does, then a frame whose bytes the first frame holds.
//   - two frames that do, then a frame the two before it hold. Each MPEG-1 stereo frame of
//     128 kbit/s holds 381 bytes of audio data.
//   - an MPEG-2 stream, whose side information gives the offset in 8 bits, not 9.
//   - a frame with a CRC, whose side information starts 2 bytes later.
//   - frames that end before a frame that has every byte it needs.
//   - a frame of another stream in the chain.
func TestMissingReservoir(t *testing.T) {
	t.Parallel()

	cd := frameHeader(mpeg1, 9, 0)
	low := frameHeader(mpeg2, 4, 0)

	protected := frameHeader(mpeg1, 9, 0)
	protected[1] &^= 1

	tests := []struct {
		name    string
		data    []byte
		missing int
		ok      bool
	}{
		{name: "none missing", data: reserved(cd, 417, 2, 0, 0), missing: 0, ok: true},
		{name: "one missing", data: reserved(cd, 417, 2, 200, 381), missing: 1, ok: true},
		{name: "two missing", data: reserved(cd, 417, 0, 200, 382, 511), missing: 2, ok: true},
		{name: "MPEG-2", data: reserved(low, 104, 0, 255, 83), missing: 1, ok: true},
		{name: "CRC", data: reserved(protected, 417, 2, 300, 10), missing: 1, ok: true},
		{name: "cut short", data: reserved(cd, 417, 0, 200, 382)[:417+10], ok: false},
		{
			name: "another stream", data: append(reserved(cd, 417, 0, 200), reserved(low, 104, 0, 0)...),
			ok: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			missing, ok := MissingReservoir(tt.data)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.missing, missing)
		})
	}
}

// TestMPEGFrameXing covers reading the Xing or Info header of a stream's first frame:
//   - a Xing header with the frame count, the stream size and the table of contents.
//   - an Info header with no fields.
//   - a header whose table of contents is cut off, which reads without it.
//   - a header cut off before a count its flags name, which does not read.
//   - a frame without the header.
func TestMPEGFrameXing(t *testing.T) {
	t.Parallel()

	head := frameHeader(mpeg1, 9, 0)
	parsed, ok := ParseMPEGFrame(head)
	require.True(t, ok)

	toc := make([]byte, xingTOCSize)
	for i := range toc {
		toc[i] = byte(i * 2)
	}

	// withHeader returns a first frame that holds a header of the magic, flags and fields.
	withHeader := func(magic string, flags byte, fields ...byte) []byte {
		frame := frames(head, parsed.Size, 1)
		header := append([]byte(magic), 0, 0, 0, flags)
		copy(frame[parsed.InfoAt:], append(header, fields...))

		return frame
	}

	full := withHeader("Xing", xingHasFrames|xingHasSize|xingHasTOC,
		append([]byte{0, 0, 0x03, 0xe8, 0, 0x01, 0, 0}, toc...)...)
	counts := full[:parsed.InfoAt+4*xingFieldSize]

	// tests lists each frame and what its header says.
	tests := []struct {
		// name names the case.
		name string
		// data is the frame's bytes.
		data []byte
		// want is what the header says.
		want Xing
		// ok is whether the frame holds a header that reads.
		ok bool
	}{
		{name: "xing", data: full, want: Xing{TOC: toc, Frames: 1000, Size: 65536}, ok: true},
		{name: "info", data: withHeader("Info", 0), want: Xing{TOC: nil, Frames: 0, Size: 0}, ok: true},
		{name: "toc cut off", data: counts, want: Xing{TOC: nil, Frames: 1000, Size: 65536}, ok: true},
		{name: "count cut off", data: full[:parsed.InfoAt+3*xingFieldSize-1], want: Xing{}, ok: false},
		{name: "plain frame", data: frames(head, parsed.Size, 1), want: Xing{}, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := parsed.Xing(tt.data)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
