// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// wavRate is the sample rate of the test WAV files.
const wavRate = 8000

// makeWAV returns a WAV file of 16-bit stereo audio with the requested number of frames. Each
// frame's left sample is the frame index, and its right is its negative. A LIST chunk of odd length
// comes before the data, and an ID3v1 tag after it.
//
// Parameters:
//   - frames: how many frames the file has.
//
// Returns:
//   - []byte: the file.
//   - int64: the offset of the audio data in bytes.
func makeWAV(frames int) ([]byte, int64) {
	var data bytes.Buffer

	for i := range frames {
		_ = binary.Write(&data, binary.LittleEndian, int16(i%30000))
		_ = binary.Write(&data, binary.LittleEndian, -int16(i%30000))
	}

	list := []byte("INFOISFT\x05\x00\x00\x00gofi\x00")

	var out bytes.Buffer

	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	out.WriteString("WAVEfmt ")
	for _, field := range []any{
		uint32(16), uint16(1), uint16(2), uint32(wavRate), uint32(wavRate * 4), uint16(4), uint16(16),
	} {
		_ = binary.Write(&out, binary.LittleEndian, field)
	}
	out.WriteString("LIST")
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(list)))
	out.Write(list)
	out.WriteByte(0)
	out.WriteString("data")
	_ = binary.Write(&out, binary.LittleEndian, uint32(data.Len()))

	dataStart := int64(out.Len())

	out.Write(data.Bytes())
	out.Write(append([]byte("TAG"), make([]byte, 125)...))

	file := out.Bytes()
	binary.LittleEndian.PutUint32(file[4:], uint32(len(file)-8))

	return file, dataStart
}

// TestWAV covers splicing a WAV file:
//   - the range starts at the exact frame of the offset.
//   - the stream decodes from that frame to the last one and no further.
//   - an offset past the end starts at the last frame.
func TestWAV(t *testing.T) {
	t.Parallel()

	file, dataStart := makeWAV(4 * wavRate)

	tests := []struct {
		// name names the case.
		name string
		// offset is where to start.
		offset time.Duration
		// frame is the frame the stream starts at.
		frame int
	}{
		{name: "partway", offset: 1500 * time.Millisecond, frame: 12000},
		{name: "past the end", offset: time.Hour, frame: 4*wavRate - 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeFile{contentType: "audio/wav", data: file}

			stream, err := Open(t.Context(), fake, tt.offset)
			require.NoError(t, err)

			assert.Equal(t, audio.CodecWAV, stream.Codec)
			assert.Equal(t, time.Duration(tt.frame)*time.Second/wavRate, stream.Start)
			assert.Equal(t, 4*time.Second, stream.Length)
			assert.Equal(t, []int64{0, dataStart + int64(tt.frame)*4}, fake.requests())

			frames, _ := decodeAll(t, stream, audio.CodecWAV)
			require.Len(t, frames, 4*wavRate-tt.frame, "the stream ends with the data")
			assert.InDelta(t, float64(tt.frame%30000)/32768, frames[0][0], 1e-9)
			assert.InDelta(t, -float64(tt.frame%30000)/32768, frames[0][1], 1e-9)
		})
	}
}

// TestWAVBadHeaders covers WAV files a splice cannot read. They have data before their format, no
// data, or a data chunk with no whole frame.
func TestWAVBadHeaders(t *testing.T) {
	t.Parallel()

	riff := func(chunks ...[]byte) []byte {
		out := []byte("RIFF\x00\x00\x00\x00WAVE")
		for _, chunk := range chunks {
			out = append(out, chunk...)
		}

		return out
	}

	format := append([]byte("fmt \x10\x00\x00\x00"), 1, 0, 2, 0, 0x40, 0x1f, 0, 0, 0, 0x7d, 0, 0, 4, 0, 16, 0)

	tests := []struct {
		// name names the case.
		name string
		// file is the WAV file's bytes.
		file []byte
	}{
		{name: "data first", file: riff([]byte("data\x04\x00\x00\x00abcd"), format)},
		{name: "no data", file: riff(format)},
		{name: "no whole frame", file: riff(format, []byte("data\x02\x00\x00\x00ab"))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Open(t.Context(), &fakeFile{contentType: "audio/wav", data: tt.file}, time.Second)
			require.ErrorIs(t, err, errBadHeader)
		})
	}
}
