// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

const (
	// flacStreamInfoSize is the size of a STREAMINFO body.
	flacStreamInfoSize = 34
	// flacPackedAt is the offset in a STREAMINFO body of the sample rate, whose bits come before
	// those of the channel count and the bit depth.
	flacPackedAt = 10
)

// flacFile returns the start of a FLAC stream whose first metadata block has blockType and length,
// holding a STREAMINFO with rate and bits.
//
// Parameters:
//   - blockType: the block's type.
//   - length: the block's length in bytes.
//   - rate: the sample rate in Hz.
//   - bits: the bits per sample.
//
// Returns:
//   - []byte: the start of the stream.
func flacFile(blockType metadata.Type, length, rate, bits uint32) []byte {
	out := append([]byte(flacMagic), byte(blockType)|0x80)
	out = append(out, byte(length>>16), byte(length>>8), byte(length))

	info := make([]byte, flacStreamInfoSize)
	binary.BigEndian.PutUint16(info, 4096)
	binary.BigEndian.PutUint16(info[2:], 4096)
	binary.BigEndian.PutUint32(info[flacPackedAt:], rate<<12|1<<9|(bits-1)<<4)

	return append(out, info...)
}

// TestFLAC covers reading STREAMINFO:
//   - CD audio.
//   - 24-bit 192 kHz audio.
//   - the highest rate and depth the fields hold.
//   - a stream after an ID3v2 tag.
func TestFLAC(t *testing.T) {
	t.Parallel()

	// tests lists each stream and the format it declares.
	tests := []struct {
		// name names the case.
		name string
		// file is the start of the file.
		file []byte
		// want is the format.
		want Info
	}{
		{
			name: "CD", file: flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 44_100, 16),
			want: Info{Codec: "FLAC", BitDepth: 16, SampleRate: 44_100},
		},
		{
			name: "hi-res", file: flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 192_000, 24),
			want: Info{Codec: "FLAC", BitDepth: 24, SampleRate: 192_000},
		},
		{
			name: "field limits", file: flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 1<<20-1, 32),
			want: Info{Codec: "FLAC", BitDepth: 32, SampleRate: 1<<20 - 1},
		},
		{
			name: "after ID3v2",
			file: append([]byte("ID3\x04\x00\x00\x00\x00\x00\x02\x00\x00"),
				flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 48_000, 16)...),
			want: Info{Codec: "FLAC", BitDepth: 16, SampleRate: 48_000},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info, err := probeBytes(t, tt.file)
			require.NoError(t, err)
			assert.Equal(t, tt.want, info)
		})
	}
}

// TestFLACUnrecognized covers FLAC streams the probe cannot read:
//   - a first block that is not STREAMINFO.
//   - a STREAMINFO shorter than its fields.
//   - no sample rate.
//   - a stream cut off inside STREAMINFO.
func TestFLACUnrecognized(t *testing.T) {
	t.Parallel()

	whole := flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 44_100, 16)

	// tests maps each case to its file.
	tests := map[string][]byte{
		"not STREAMINFO": flacFile(metadata.TypeVorbisComment, flacStreamInfoSize, 44_100, 16),
		"short block":    flacFile(metadata.TypeStreamInfo, flacStreamInfoSize-1, 44_100, 16),
		"no sample rate": flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 0, 16),
		"cut off":        whole[:len(whole)-1],
	}

	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := probeBytes(t, file)
			require.ErrorIs(t, err, ErrUnrecognized)
		})
	}
}
