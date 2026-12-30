// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package flactest

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/flac-decoder"
	"github.com/nicholas-fedor/flac-decoder/frame"
	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// TestFile covers that a decoder reads a file back as it was described, for mono, stereo, a short last
// frame, and more frames than a one-byte number counts. Each frame is whole and starts where Encode
// says.
func TestFile(t *testing.T) {
	t.Parallel()

	for _, channels := range []int{1, 2} {
		points := []metadata.SeekPoint{{Sample: 0, Offset: 0, BlockSize: 64}, {Sample: 128, Offset: 9, BlockSize: 64}}
		made := File{
			Sample:   func(index, channel int) int16 { return int16(index*7 - 9_000*channel) },
			Metadata: []Block{{Type: metadata.TypePadding, Body: make([]byte, 300)}, SeekTable(points...)},
			Rate:     48_000, Channels: channels, BlockSize: 64, Samples: 200*64 - 10,
		}

		file, starts := made.Encode()
		require.Len(t, starts, 200)

		for i, start := range starts {
			end := len(file)
			if i+1 < len(starts) {
				end = starts[i+1]
			}

			require.True(t, frame.CheckCRC(file[start:end]), "frame %d", i)
		}

		blocks, err := metadata.Read(bytes.NewReader(file))
		require.NoError(t, err)
		assert.Equal(t, points, blocks.SeekTable)
		assert.Empty(t, blocks.Malformed)

		dec, err := flac.Open(t.Context(), bytes.NewReader(file))
		require.NoError(t, err)
		assert.Equal(t, flac.Info{SampleRate: 48_000, Channels: channels, BitDepth: 16}, dec.Info())

		samples := make([]int32, made.Samples*channels)

		read, err := dec.Read(samples)
		require.NoError(t, err)
		require.Equal(t, len(samples), read)

		_, err = dec.Read(make([]int32, channels))
		require.ErrorIs(t, err, io.EOF, "the file ends there")

		for i, sample := range samples {
			require.Equal(t, int32(made.Sample(i/channels, i%channels)), sample, "sample %d", i)
		}
	}
}

// TestFileSilent covers a file without samples of its own, which plays silence of the whole length and
// has comments that read back.
func TestFileSilent(t *testing.T) {
	t.Parallel()

	made := File{
		Sample: nil, Metadata: []Block{VorbisComment("TITLE=Angel", "ARTIST=")},
		Rate: 8000, Channels: 2, BlockSize: 4096, Samples: 10_000,
	}

	file, _ := made.Encode()

	blocks, err := metadata.Read(bytes.NewReader(file))
	require.NoError(t, err)
	assert.Equal(t, []metadata.Field{{Name: "TITLE", Value: "Angel"}, {Name: "ARTIST", Value: ""}},
		blocks.VorbisComment.Fields)

	dec, err := flac.Open(t.Context(), bytes.NewReader(file))
	require.NoError(t, err)

	samples := []int32{0: 1, 2 * 10_000: 0}

	read, err := dec.Read(samples)
	require.NoError(t, err)
	assert.Equal(t, make([]int32, 2*10_000), samples[:read])
}
