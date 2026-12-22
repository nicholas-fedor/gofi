// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chunk returns a RIFF chunk with id and body, padded to an even size.
//
// Parameters:
//   - id: the chunk's ID.
//   - body: its body.
//
// Returns:
//   - []byte: the chunk.
func chunk(id string, body []byte) []byte {
	out := binary.LittleEndian.AppendUint32([]byte(id), uint32(len(body)))
	out = append(out, body...)

	if len(body)%2 == 1 {
		out = append(out, 0)
	}

	return out
}

// fmtBody returns the plain 16-byte body of a fmt chunk for stereo audio.
//
// Parameters:
//   - tag: the format tag.
//   - rate: the sample rate in Hz.
//   - bits: the bits per sample.
//
// Returns:
//   - []byte: the body.
func fmtBody(tag uint16, rate uint32, bits uint16) []byte {
	body := binary.LittleEndian.AppendUint16(nil, tag)
	body = binary.LittleEndian.AppendUint16(body, 2)
	body = binary.LittleEndian.AppendUint32(body, rate)
	body = binary.LittleEndian.AppendUint32(body, rate*uint32(bits)/4)
	body = binary.LittleEndian.AppendUint16(body, bits/4)

	return binary.LittleEndian.AppendUint16(body, bits)
}

// extensibleBody returns the body of a 40-byte fmt chunk in the WAVE_FORMAT_EXTENSIBLE form.
//
// Parameters:
//   - sub: the format tag of the subformat.
//   - rate: the sample rate in Hz.
//   - bits: the bits each sample takes.
//   - valid: how many bits of each sample are audio.
//
// Returns:
//   - []byte: the body.
func extensibleBody(sub uint16, rate uint32, bits, valid uint16) []byte {
	body := fmtBody(formatExtensible, rate, bits)
	body = binary.LittleEndian.AppendUint16(body, 22)
	body = binary.LittleEndian.AppendUint16(body, valid)
	body = binary.LittleEndian.AppendUint32(body, 3)
	body = binary.LittleEndian.AppendUint16(body, sub)

	return append(body, "\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"...)
}

// wavFile returns a WAV file of chunks after its RIFF WAVE header.
//
// Parameters:
//   - chunks: the chunks.
//
// Returns:
//   - []byte: the file.
func wavFile(chunks ...[]byte) []byte {
	var body []byte

	for _, c := range chunks {
		body = append(body, c...)
	}

	out := binary.LittleEndian.AppendUint32([]byte(riffMagic), uint32(len(body)+4))

	return append(append(out, waveMagic...), body...)
}

// TestWAV covers reading the fmt chunk:
//   - integer and float PCM.
//   - 24-bit samples in the WAVE_FORMAT_EXTENSIBLE format.
//   - a WAVE_FORMAT_EXTENSIBLE chunk that gives no valid bit count.
//   - a compressed format without a bit depth.
//   - finding the fmt chunk after odd-sized chunks that are padded.
func TestWAV(t *testing.T) {
	t.Parallel()

	pcm := chunk(fmtChunk, fmtBody(formatPCM, 48_000, 16))

	// tests lists each file and the format it declares.
	tests := []struct {
		// name names the case.
		name string
		// file is the WAV file.
		file []byte
		// want is the format.
		want Info
	}{
		{name: "pcm", file: wavFile(pcm), want: Info{Codec: "WAV", BitDepth: 16, SampleRate: 48_000}},
		{
			name: "float", file: wavFile(chunk(fmtChunk, fmtBody(formatFloat, 44_100, 32))),
			want: Info{Codec: "WAV", BitDepth: 32, SampleRate: 44_100},
		},
		{
			name: "extensible", file: wavFile(chunk(fmtChunk, extensibleBody(formatPCM, 96_000, 32, 24))),
			want: Info{Codec: "WAV", BitDepth: 24, SampleRate: 96_000},
		},
		{
			name: "extensible without valid bits",
			file: wavFile(chunk(fmtChunk, extensibleBody(formatPCM, 44_100, 16, 0))),
			want: Info{Codec: "WAV", BitDepth: 16, SampleRate: 44_100},
		},
		{
			name: "compressed", file: wavFile(chunk(fmtChunk, fmtBody(0x11, 22_050, 4))),
			want: Info{Codec: "WAV", BitDepth: 0, SampleRate: 22_050},
		},
		{
			name: "after padded chunks",
			file: wavFile(chunk("JUNK", make([]byte, 27)), chunk("bext", []byte("x")), pcm),
			want: Info{Codec: "WAV", BitDepth: 16, SampleRate: 48_000},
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

// TestWAVUnrecognized covers WAV files the probe cannot read:
//   - a short fmt chunk.
//   - no sample rate.
//   - a fmt chunk cut off by the end of the file.
//   - no fmt chunk before the data ends.
//   - more chunks before the fmt chunk than a WAV file has.
func TestWAVUnrecognized(t *testing.T) {
	t.Parallel()

	many := make([][]byte, 0, maxChunks+1)
	for range maxChunks {
		many = append(many, chunk("JUNK", nil))
	}

	many = append(many, chunk(fmtChunk, fmtBody(formatPCM, 44_100, 16)))

	cut := wavFile(chunk(fmtChunk, fmtBody(formatPCM, 44_100, 16)))

	// tests maps each case to its file.
	tests := map[string][]byte{
		"short fmt":      wavFile(chunk(fmtChunk, make([]byte, 14))),
		"no sample rate": wavFile(chunk(fmtChunk, fmtBody(formatPCM, 0, 16))),
		"cut off":        cut[:len(cut)-4],
		"no fmt":         wavFile(chunk("data", make([]byte, 8))),
		"too many":       wavFile(many...),
	}

	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := probeBytes(t, file)
			require.ErrorIs(t, err, ErrUnrecognized)
		})
	}
}
