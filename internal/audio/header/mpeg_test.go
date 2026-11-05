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
