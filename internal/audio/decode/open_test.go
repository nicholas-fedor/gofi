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

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// wavRate is the rate of the WAV stream the tests build.
const wavRate = 44100

// TestWholeReader covers the whole reader as a correct reader over a stream that returns one
// byte at a time, ending with a bare io.EOF.
func TestWholeReader(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("frames"), 1000)
	reader := wholeReader{ReadCloser: io.NopCloser(iotest.OneByteReader(bytes.NewReader(data)))}

	require.NoError(t, iotest.TestReader(reader, data))
}

// TestOpenWAVShortReads covers a 16-bit stereo WAV stream whose reads come back short, as they
// do from a read-ahead that has buffered less than the size of the read. Every frame decodes in
// place, and none is cut in two.
func TestOpenWAVShortReads(t *testing.T) {
	t.Parallel()

	const frames = 3000

	var out bytes.Buffer

	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(36+frames*4))
	out.WriteString("WAVEfmt ")

	for _, field := range []any{uint32(16), uint16(1), uint16(2), uint32(wavRate), uint32(wavRate * 4), uint16(4), uint16(16)} {
		_ = binary.Write(&out, binary.LittleEndian, field)
	}

	out.WriteString("data")
	_ = binary.Write(&out, binary.LittleEndian, uint32(frames*4))

	for i := range frames {
		_ = binary.Write(&out, binary.LittleEndian, int16(i))
		_ = binary.Write(&out, binary.LittleEndian, -int16(i))
	}

	in := Input{Body: io.NopCloser(iotest.HalfReader(bytes.NewReader(out.Bytes()))), Path: "", Codec: audio.CodecWAV, Rate: 0}

	dec, err := Open(t.Context(), in, nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	got := make([][2]float64, 0, frames)
	buf := make([][2]float64, 700)

	for {
		n, ok := dec.Stream.Stream(buf)
		got = append(got, buf[:n]...)

		if !ok || n == 0 {
			break
		}
	}

	require.Len(t, got, frames)

	for _, i := range []int{0, 1, 1234, frames - 1} {
		assert.InDelta(t, float64(i)/(1<<15), got[i][0], 1e-9, "frame %d", i)
		assert.InDelta(t, -float64(i)/(1<<15), got[i][1], 1e-9, "frame %d", i)
	}
}
