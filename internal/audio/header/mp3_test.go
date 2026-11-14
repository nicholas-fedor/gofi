// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// frameHeader returns a layer III frame header with the given fields and no padding.
func frameHeader(version, bitrate, rate uint32) []byte {
	head := uint32(syncWord)<<syncShift | version<<versionShift | layer3<<layerShift | 1<<16 |
		bitrate<<bitrateShift | rate<<rateShift

	return binary.BigEndian.AppendUint32(nil, head)
}

// frames returns n frames whose header is head, each filled to size bytes.
func frames(head []byte, size, n int) []byte {
	out := make([]byte, 0, size*n)

	for range n {
		out = append(out, head...)
		out = append(out, make([]byte, size-len(head))...)
	}

	return out
}

// reserved returns frames whose header is head, each filled to size bytes. Frame i's audio data
// begins backs[i] bytes before it. Then extra frames follow that need no earlier bytes.
//
// Parameters:
//   - head: the frame header.
//   - size: the length of each frame.
//   - extra: how many frames follow with no earlier bytes needed.
//   - backs: each frame's main_data_begin.
//
// Returns:
//   - []byte: the frames.
func reserved(head []byte, size, extra int, backs ...int) []byte {
	out := frames(head, size, len(backs)+extra)

	side := frameHeaderSize
	if binary.BigEndian.Uint32(head)>>protectionShift&1 == 0 {
		side += crcSize
	}

	mpeg1Frame := binary.BigEndian.Uint32(head)>>versionShift&twoBits == mpeg1

	for i, back := range backs {
		at := i*size + side
		if mpeg1Frame {
			out[at], out[at+1] = byte(back>>1), byte(back&1)<<7
		} else {
			out[at] = byte(back)
		}
	}

	return out
}

// TestParseFrame covers reading frame headers. It covers the sample rate and length of MPEG-1,
// MPEG-2 and MPEG-2.5 frames with and without padding. It also covers the headers no layer III
// frame has.
func TestParseFrame(t *testing.T) {
	t.Parallel()

	padded := frameHeader(mpeg1, 9, 0)
	padded[2] |= 1 << 1

	// tests lists each header and the frame it describes.
	tests := []struct {
		// name names the case.
		name string
		// head is the frame header.
		head []byte
		// want is the frame, or the zero frame when the header is not a layer III frame.
		want frame
		// ok is whether the header is a layer III frame.
		ok bool
	}{
		{name: "MPEG-1 128 kbps", head: frameHeader(mpeg1, 9, 0), want: frame{rate: 44_100, size: 417}, ok: true},
		{name: "MPEG-1 padded", head: padded, want: frame{rate: 44_100, size: 418}, ok: true},
		{name: "MPEG-1 48 kHz", head: frameHeader(mpeg1, 14, 1), want: frame{rate: 48_000, size: 960}, ok: true},
		{name: "MPEG-2 32 kbps", head: frameHeader(mpeg2, 4, 0), want: frame{rate: 22_050, size: 104}, ok: true},
		{name: "MPEG-2.5 8 kbps", head: frameHeader(0, 1, 2), want: frame{rate: 8_000, size: 72}, ok: true},
		{name: "no sync", head: []byte{0xff, 0x00, 0x00, 0x00}},
		{name: "reserved version", head: frameHeader(versionReserved, 9, 0)},
		{name: "free bitrate", head: frameHeader(mpeg1, bitrateFree, 0)},
		{name: "bad bitrate", head: frameHeader(mpeg1, bitrateBad, 0)},
		{name: "reserved rate", head: frameHeader(mpeg1, 9, rateReserved)},
		{name: "layer II", head: binary.BigEndian.AppendUint32(nil, 0xfffd9000)},
		{name: "ADTS AAC", head: []byte{0xff, 0xf1, 0x50, 0x80}},
		{name: "reserved emphasis", head: append(frameHeader(mpeg1, 9, 0)[:3], 0x02)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := parseFrame(tt.head)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestMP3 covers finding the first frame:
//   - frames from the start of the file.
//   - frames after junk that hold a false sync word.
//   - a lone frame that fills a short file.
//   - a first frame whose length runs past the end of the file.
//   - frames confirmed by a header that ends the search window.
func TestMP3(t *testing.T) {
	t.Parallel()

	cd := frameHeader(mpeg1, 9, 0)
	falseSync := append([]byte{0x00, 0x00}, frameHeader(mpeg1, 1, 0)...)

	// tests lists each file and the sample rate of its stream.
	tests := map[string]struct {
		// file is the file.
		file []byte
		// rate is the sample rate.
		rate int
	}{
		"frames":     {file: frames(cd, 417, 3), rate: 44_100},
		"after junk": {file: append(falseSync, frames(frameHeader(mpeg2, 4, 1), 96, 2)...), rate: 24_000},
		"lone frame": {file: frames(cd, 417, 1), rate: 44_100},
		"long frame": {file: frames(cd, 417, 1)[:200], rate: 44_100},
		"window end": {file: append(make([]byte, mp3Window-417-4), frames(cd, 417, 2)...), rate: 44_100},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			info, err := probeBytes(t, tt.file)
			require.NoError(t, err)
			assert.Equal(t, Info{Codec: "MP3", BitDepth: 0, SampleRate: tt.rate, InputRate: 0}, info)
		})
	}
}

// TestMP3Unrecognized covers files with no MP3 stream the probe can confirm:
//   - no sync word.
//   - a frame header whose next frame is not where its length says.
//   - frames that start past the search window.
func TestMP3Unrecognized(t *testing.T) {
	t.Parallel()

	cd := frameHeader(mpeg1, 9, 0)
	unconfirmed := append(append([]byte{0}, frames(cd, 417, 1)...), make([]byte, 8)...)

	// tests maps each case to its file.
	tests := map[string][]byte{
		"no sync":       make([]byte, 1024),
		"unconfirmed":   unconfirmed,
		"past window":   append(make([]byte, mp3Window), frames(cd, 417, 2)...),
		"rate mismatch": append(frames(cd, 417, 1), frames(frameHeader(mpeg1, 9, 1), 384, 1)...),
	}

	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := probeBytes(t, file)
			require.ErrorIs(t, err, ErrUnrecognized)
		})
	}
}

// TestMP3Samples covers the frame counts of a stream's first frame. A Xing header and a VBRI one
// each give the stream's samples. These give none: an Info header without the count, one cut off
// before it, a frame without either header and bytes that are no frame.
func TestMP3Samples(t *testing.T) {
	t.Parallel()

	head := frameHeader(mpeg1, 9, 0)
	parsed, ok := ParseMPEGFrame(head)
	require.True(t, ok)

	// withAt returns a first frame that holds header at offset at.
	withAt := func(at int, header ...byte) []byte {
		frame := frames(head, parsed.Size, 1)
		copy(frame[at:], header)

		return frame
	}

	xing := withAt(parsed.InfoAt, 'X', 'i', 'n', 'g', 0, 0, 0, 0x0f, 0, 0, 0x03, 0xe8)
	info := withAt(parsed.InfoAt, 'I', 'n', 'f', 'o', 0, 0, 0, 0x0e, 0, 0, 0x03, 0xe8)
	vbri := withAt(vbriAt, 'V', 'B', 'R', 'I', 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x07, 0xd0)

	for name, tc := range map[string]struct {
		data []byte
		want int64
	}{
		"xing":          {data: xing, want: 1000 * 1152},
		"vbri":          {data: vbri, want: 2000 * 1152},
		"no count":      {data: info, want: 0},
		"cut off":       {data: xing[:parsed.InfoAt+2*xingFieldSize+2], want: 0},
		"plain frame":   {data: frames(head, parsed.Size, 1), want: 0},
		"not a frame":   {data: []byte("not an mp3 frame"), want: 0},
		"no mpeg frame": {data: nil, want: 0},
	} {
		assert.Equal(t, tc.want, mp3Samples(tc.data), name)
	}
}
