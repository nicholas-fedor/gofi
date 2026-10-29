// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// fileBody is a file's body, which can seek, as a local file can.
type fileBody struct {
	*bytes.Reader
}

// wavFormat is what a fmt chunk says.
type wavFormat struct {
	// Channels is the channel count.
	Channels uint16
	// rate is the sample rate.
	rate uint32
	// block is the block size.
	block uint16
	// bits is the sample size.
	bits uint16
}

// Close does nothing.
//
// Returns:
//   - error: always nil.
func (fileBody) Close() error { return nil }

// wavChunk returns a chunk with its ID, a declared size and a body.
//
// Parameters:
//   - id: the chunk's ID.
//   - declared: the size its header declares.
//   - body: its body, which may be shorter than declared.
//
// Returns:
//   - []byte: the chunk.
func wavChunk(id string, declared uint32, body []byte) []byte {
	head := make([]byte, wavChunkHead, wavChunkHead+len(body))
	copy(head, id)
	binary.LittleEndian.PutUint32(head[4:], declared)

	return append(head, body...)
}

// fmtChunk returns a plain fmt chunk.
//
// Parameters:
//   - format: what it says.
//
// Returns:
//   - []byte: the chunk.
func fmtChunk(format wavFormat) []byte {
	body := make([]byte, wavFmtBody)
	binary.LittleEndian.PutUint16(body, 1)
	binary.LittleEndian.PutUint16(body[2:], format.Channels)
	binary.LittleEndian.PutUint32(body[4:], format.rate)
	binary.LittleEndian.PutUint16(body[12:], format.block)
	binary.LittleEndian.PutUint16(body[14:], format.bits)

	return wavChunk("fmt ", wavFmtBody, body)
}

// wavFile returns a RIFF WAVE file of chunks.
//
// Parameters:
//   - chunks: the chunks, in order.
//
// Returns:
//   - []byte: the file.
func wavFile(chunks ...[]byte) []byte {
	file := []byte("RIFF\x00\x00\x00\x00WAVE")
	for _, chunk := range chunks {
		file = append(file, chunk...)
	}

	return file
}

// stereo16 is CD audio's fmt chunk.
var stereo16 = wavFormat{Channels: 2, rate: 44_100, block: 4, bits: 16}

// TestCheckWAVPasses covers a WAV file whose header the decoder reads safely, with a tag chunk
// before its samples. A file comes back as it is from its start. A stream comes back with every
// byte, read whole.
func TestCheckWAVPasses(t *testing.T) {
	t.Parallel()

	samples := bytes.Repeat([]byte{1, 2, 3, 4}, 1000)
	file := wavFile(wavChunk("LIST", 4, []byte("INFO")), fmtChunk(stereo16), wavChunk("data", 4000, samples))

	checked, err := checkWAV(fileBody{Reader: bytes.NewReader(file)})
	require.NoError(t, err)

	read, err := io.ReadAll(checked)
	require.NoError(t, err)
	assert.Equal(t, file, read, "a file is read again from its start")

	checked, err = checkWAV(streamBody{Reader: bytes.NewReader(file)})
	require.NoError(t, err)
	require.NoError(t, iotest.TestReader(checked, file))
}

// TestCheckWAVRefuses covers the headers the decoder would read unsafely:
//   - a chunk that declares more than the file holds or more than tags take.
//   - a fmt chunk of a size, channels, rate, sample size or block it cannot play.
//   - samples before the fmt chunk.
//   - samples that start too far into a stream.
//   - a file that is not WAV.
func TestCheckWAVRefuses(t *testing.T) {
	t.Parallel()

	data := wavChunk("data", 4, []byte{0, 0, 0, 0})
	format := func(change func(*wavFormat)) []byte {
		changed := stereo16
		change(&changed)

		return fmtChunk(changed)
	}

	files := map[string][]byte{
		"chunk past the end":  wavFile(wavChunk("JUNK", 1<<31, nil), fmtChunk(stereo16), data),
		"fmt too long":        wavFile(wavChunk("fmt ", 1<<20, make([]byte, 1<<20)), data),
		"no Channels":         wavFile(format(func(f *wavFormat) { f.Channels = 0 }), data),
		"no rate":             wavFile(format(func(f *wavFormat) { f.rate = 0 }), data),
		"rate past audio":     wavFile(format(func(f *wavFormat) { f.rate = 1_000_000 }), data),
		"32-bit samples":      wavFile(format(func(f *wavFormat) { f.bits = 32 }), data),
		"block too short":     wavFile(format(func(f *wavFormat) { f.block = 1 }), data),
		"samples before fmt":  wavFile(data, fmtChunk(stereo16)),
		"not RIFF":            []byte("RIFX\x00\x00\x00\x00WAVEfmt "),
		"no samples at all":   wavFile(fmtChunk(stereo16)),
		"tags past the limit": wavFile(wavChunk("JUNK", wavChunkMax+2, make([]byte, wavChunkMax+2)), data),
	}

	for name, file := range files {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := checkWAV(fileBody{Reader: bytes.NewReader(file)})
			require.Error(t, err)

			if name != "no samples at all" {
				require.ErrorIs(t, err, errBadWAV)
			}
		})
	}

	far := wavFile(wavChunk("JUNK", wavStreamPeekMax, make([]byte, wavStreamPeekMax)), fmtChunk(stereo16), data)

	_, err := checkWAV(streamBody{Reader: bytes.NewReader(far)})
	require.ErrorIs(t, err, errBadWAV, "a stream's samples start past what is read ahead")

	_, err = checkWAV(fileBody{Reader: bytes.NewReader(far)})
	require.NoError(t, err, "a file's samples may start anywhere it holds")
}

// TestDecodeMalformedWAV covers a malformed WAV file failing to decode, rather than the decoder
// reading a block size of 0.
func TestDecodeMalformedWAV(t *testing.T) {
	t.Parallel()

	file := wavFile(fmtChunk(wavFormat{Channels: 2, rate: 44_100, block: 0, bits: 16}), wavChunk("data", 4, make([]byte, 4)))

	_, err := Decode(t.Context(), fileBody{Reader: bytes.NewReader(file)}, media.CodecWAV)
	require.ErrorIs(t, err, errBadWAV)
}
