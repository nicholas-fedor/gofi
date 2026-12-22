// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Raw header values the test frames are built from.
const (
	// mpeg1 is the version bits of MPEG-1.
	mpeg1 = 3
	// mpeg2 is the version bits of MPEG-2.
	mpeg2 = 2
	// layer1 is the layer bits of Layer I.
	layer1 = 3
	// layer2 is the layer bits of Layer II.
	layer2 = 2
	// layer3 is the layer bits of Layer III.
	layer3 = 1
)

// frameHeader returns an unprotected frame header with a version, a layer, a bitrate index, and a
// sample rate index, and no padding.
//
// Parameters:
//   - version: the version bits.
//   - layer: the layer bits.
//   - bitrate: the bitrate index.
//   - rate: the sample rate index.
//
// Returns:
//   - []byte: the 4 bytes of the header.
func frameHeader(version, layer, bitrate, rate uint32) []byte {
	return binary.BigEndian.AppendUint32(nil, 0x7ff<<21|version<<19|layer<<17|1<<16|bitrate<<12|rate<<10)
}

// frames returns n frames whose header is head, each filled to size bytes.
//
// Parameters:
//   - head: the frame header.
//   - size: the size of each frame in bytes.
//   - n: how many frames to return.
//
// Returns:
//   - []byte: the frames.
func frames(head []byte, size, n int) []byte {
	out := make([]byte, 0, size*n)

	for range n {
		out = append(out, head...)
		out = append(out, make([]byte, size-len(head))...)
	}

	return out
}

// TestMP3 covers finding the first frame:
//   - frames from the start of the file.
//   - frames after junk that hold a false sync word.
//   - one frame that fills a short file.
//   - a first frame whose length runs past the end of the file.
//   - frames confirmed by a header that ends the search window.
func TestMP3(t *testing.T) {
	t.Parallel()

	cd := frameHeader(mpeg1, layer3, 9, 0)
	falseSync := append([]byte{0x00, 0x00}, frameHeader(mpeg1, layer3, 1, 0)...)

	// tests lists each file and the sample rate of its stream.
	tests := map[string]struct {
		// file is the start of the MP3 file.
		file []byte
		// rate is the sample rate.
		rate int
	}{
		"frames":     {file: frames(cd, 417, 3), rate: 44_100},
		"after junk": {file: append(falseSync, frames(frameHeader(mpeg2, layer3, 4, 1), 96, 2)...), rate: 24_000},
		"lone frame": {file: frames(cd, 417, 1), rate: 44_100},
		"long frame": {file: frames(cd, 417, 1)[:200], rate: 44_100},
		"window end": {file: append(make([]byte, mpegWindow-417-4), frames(cd, 417, 2)...), rate: 44_100},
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

	cd := frameHeader(mpeg1, layer3, 9, 0)
	unconfirmed := append(append([]byte{0}, frames(cd, 417, 1)...), make([]byte, 8)...)

	// tests maps each case to its file.
	tests := map[string][]byte{
		"no sync":       make([]byte, 1024),
		"unconfirmed":   unconfirmed,
		"past window":   append(make([]byte, mpegWindow), frames(cd, 417, 2)...),
		"rate mismatch": append(frames(cd, 417, 1), frames(frameHeader(mpeg1, layer3, 9, 1), 384, 1)...),
	}

	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := probeBytes(t, file)
			require.ErrorIs(t, err, ErrUnrecognized)
		})
	}
}

// TestMP3Samples covers the lengths a stream's first frame gives.
//
// A Xing tag and a VBRI one give the frame count, which a LAME extension's delay and padding
// shorten. The tag lies after the side information even in a frame with a CRC. A tag without a
// frame count and a frame without a tag give no length.
func TestMP3Samples(t *testing.T) {
	t.Parallel()

	head := frameHeader(mpeg1, layer3, 9, 0)
	protected := frameHeader(mpeg1, layer3, 9, 0)
	protected[1] &^= 1

	// first returns a 417-byte first frame that starts with a header and has a tag at an offset.
	first := func(head []byte, at int, tag ...byte) []byte {
		frame := frames(head, 417, 1)
		copy(frame[at:], tag)

		return frame
	}

	xing := []byte{'X', 'i', 'n', 'g', 0, 0, 0, 1, 0, 0, 0x03, 0xe8}
	lame := append([]byte("LAME3.100"), make([]byte, 15)...)
	lame[21], lame[22], lame[23] = 0x24, 0x03, 0xe8

	for name, tc := range map[string]struct {
		file []byte
		want int64
	}{
		"xing":        {file: first(head, 36, xing...), want: 1000 * 1152},
		"lame":        {file: first(head, 36, append(xing, lame...)...), want: 1000*1152 - 576 - 1000},
		"protected":   {file: first(protected, 36, xing...), want: 1000 * 1152},
		"vbri":        {file: first(head, 36, 'V', 'B', 'R', 'I', 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x07, 0xd0), want: 2000 * 1152},
		"no count":    {file: first(head, 36, 'I', 'n', 'f', 'o', 0, 0, 0, 0x0e), want: 0},
		"plain frame": {file: frames(head, 417, 1), want: 0},
	} {
		info, err := probeBytes(t, tc.file)
		require.NoError(t, err, name)
		assert.Equal(t, tc.want, info.Samples, name)
	}
}

// TestMPEGLayers checks that the probe reports the codec of the first frame's layer.
func TestMPEGLayers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		file  []byte
		codec string
	}{
		// 128 kbit/s at 44.1 kHz, in frames of 34 slots of 4 bytes.
		{"Layer I", frames(frameHeader(mpeg1, layer1, 4, 0), 136, 3), "MP1"},
		// 128 kbit/s at 44.1 kHz.
		{"Layer II", frames(frameHeader(mpeg1, layer2, 8, 0), 417, 3), "MP2"},
		{"Layer III", frames(frameHeader(mpeg1, layer3, 9, 0), 417, 3), "MP3"},
	}

	for _, tt := range tests {
		info, err := probeBytes(t, tt.file)
		require.NoError(t, err, tt.name)
		assert.Equal(t, Info{Codec: tt.codec, BitDepth: 0, SampleRate: 44_100, InputRate: 0}, info, tt.name)
	}
}
