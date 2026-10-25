// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestWholeReader covers the whole reader as a correct reader over a stream that returns one
// byte at a time, ending with a bare io.EOF.
func TestWholeReader(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("frames"), 1000)
	reader := wholeReader{ReadCloser: io.NopCloser(iotest.OneByteReader(bytes.NewReader(data)))}

	require.NoError(t, iotest.TestReader(reader, data))
}

// TestDecodeWAVShortReads covers a 16-bit stereo WAV stream whose reads come back short, as a
// read-ahead's do when it holds less than asked: every frame decodes in place, none cut in two.
func TestDecodeWAVShortReads(t *testing.T) {
	t.Parallel()

	const frames = 3000

	var out bytes.Buffer

	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(36+frames*4))
	out.WriteString("WAVEfmt ")

	for _, field := range []any{uint32(16), uint16(1), uint16(2), uint32(seekRate), uint32(seekRate * 4), uint16(4), uint16(16)} {
		_ = binary.Write(&out, binary.LittleEndian, field)
	}

	out.WriteString("data")
	_ = binary.Write(&out, binary.LittleEndian, uint32(frames*4))

	for i := range frames {
		_ = binary.Write(&out, binary.LittleEndian, int16(i))
		_ = binary.Write(&out, binary.LittleEndian, -int16(i))
	}

	stream := &media.Stream{Body: io.NopCloser(iotest.HalfReader(bytes.NewReader(out.Bytes()))), Codec: media.CodecWAV}

	dec, err := decodeStream(t.Context(), stream, nil, 0)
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

// ffmpegUser is a source that records what the registry tells it of ffmpeg.
type ffmpegUser struct {
	// told is each thing the registry said, in order.
	told []bool
}

// errNoStream is the failure of a source that opens nothing.
var errNoStream = errors.New("no stream")

// Open opens nothing.
//
// Returns:
//   - *Stream: nil.
//   - error: always errNoStream.
func (*ffmpegUser) Open(context.Context, string) (*media.Stream, error) {
	return nil, errNoStream
}

// UseFFmpeg records what the registry said.
//
// Parameters:
//   - found: whether ffmpeg is installed.
func (u *ffmpegUser) UseFFmpeg(found bool) {
	u.told = append(u.told, found)
}

// TestRegistryTellsFFmpegUsers covers a source that depends on ffmpeg learning whether it is
// installed: as it registers, before ffmpeg is set and after, and whenever ffmpeg is set again.
func TestRegistryTellsFFmpegUsers(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	early, late := &ffmpegUser{told: nil}, &ffmpegUser{told: nil}

	registry.Register("early", early)
	registry.UseFFmpeg(new(ffmpeg.Decoder))
	registry.Register("late", late)
	registry.UseFFmpeg(nil)

	assert.Equal(t, []bool{false, true, false}, early.told)
	assert.Equal(t, []bool{true, false}, late.told)
}
