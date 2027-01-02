// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/flactest"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// The test FLAC files are stereo 16-bit at 8 kHz, in blocks of 1,024 samples, with a seek point
// every fourth block.
const (
	// flacRate is the sample rate.
	flacRate = 8000
	// flacBlock is the block size.
	flacBlock = 1024
	// flacPointEvery is how many blocks lie between seek points.
	flacPointEvery = 4
)

// flacOptions shapes a test FLAC file.
type flacOptions struct {
	// blocks is how many blocks of audio the file holds.
	blocks int
	// padding is the size of a PADDING block before the SEEKTABLE, which takes up the room of a
	// cover picture.
	padding int
	// seekTable adds a SEEKTABLE.
	seekTable bool
	// id3 puts an ID3v2 tag in front.
	id3 bool
}

// makeFLAC returns a test FLAC file and where its blocks start. Each block's left sample is the sample
// index, and its right is its negative.
//
// Parameters:
//   - opts: what to put in the file.
//
// Returns:
//   - []byte: the file.
//   - []int: the offset of each block in bytes.
func makeFLAC(opts flacOptions) ([]byte, []int) {
	made := flactest.File{
		Sample: func(index, channel int) int16 {
			sample := int16(index % 30000)
			if channel == 1 {
				return -sample
			}

			return sample
		},
		Metadata: nil, Rate: flacRate, Channels: 2, BlockSize: flacBlock,
		Samples: opts.blocks * flacBlock,
	}

	if opts.padding > 0 {
		made.Metadata = append(made.Metadata, flactest.Block{
			Type: metadata.TypePadding, Body: make([]byte, opts.padding),
		})
	}

	if opts.seekTable {
		// A first pass measures the blocks, whose sizes do not depend on the metadata.
		_, starts := made.Encode()

		points := make([]metadata.SeekPoint, 0, opts.blocks/flacPointEvery+2)

		for block := 0; block < opts.blocks; block += flacPointEvery {
			points = append(points, metadata.SeekPoint{
				Sample: int64(block * flacBlock), Offset: int64(starts[block] - starts[0]), BlockSize: flacBlock,
			})
		}

		points = append(points, metadata.SeekPoint{Sample: -1, Offset: 0, BlockSize: 0})
		made.Metadata = append(made.Metadata, flactest.SeekTable(points...))
	}

	file, starts := made.Encode()

	if opts.id3 {
		tag := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x10"), make([]byte, 16)...)
		file = append(tag, file...)

		for block := range starts {
			starts[block] += len(tag)
		}
	}

	return file, starts
}

// TestFLAC covers splicing a FLAC file at its seek points, whatever metadata lies before the
// frames:
//   - the range starts at the last seek point at or before the offset.
//   - the stream starts there, with the track's length.
//   - the stream decodes from that point's first sample.
func TestFLAC(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// opts shapes the file.
		opts flacOptions
		// offset is where to start.
		offset time.Duration
		// block is the block the stream starts at.
		block int
	}{
		{name: "between points", opts: flacOptions{blocks: 40, seekTable: true}, offset: 3 * time.Second, block: 20},
		{name: "on a point", opts: flacOptions{blocks: 40, seekTable: true}, offset: 1024 * time.Millisecond, block: 8},
		{name: "before the second point", opts: flacOptions{blocks: 40, seekTable: true}, offset: 100 * time.Millisecond, block: 0},
		{name: "past the end", opts: flacOptions{blocks: 40, seekTable: true}, offset: time.Hour, block: 36},
		{
			name: "picture past the head", opts: flacOptions{blocks: 40, seekTable: true, padding: 200 << 10, id3: true},
			offset: 3 * time.Second, block: 20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			file, starts := makeFLAC(tt.opts)
			fake := &fakeFile{contentType: "audio/flac", data: file}

			stream, err := Open(t.Context(), fake, tt.offset)
			require.NoError(t, err)

			assert.Equal(t, audio.CodecFLAC, stream.Codec)
			assert.Equal(t, time.Duration(tt.block*flacBlock)*time.Second/flacRate, stream.Start)
			assert.Equal(t, time.Duration(tt.opts.blocks*flacBlock)*time.Second/flacRate, stream.Length)

			asked := fake.requests()
			assert.Equal(t, int64(starts[tt.block]), asked[len(asked)-1])

			frames, dec := decodeAll(t, stream, audio.CodecFLAC)
			require.Len(t, frames, (tt.opts.blocks-tt.block)*flacBlock)
			assert.InDelta(t, float64(tt.block*flacBlock%30000)/32768, frames[0][0], 1e-9)
			assert.Equal(t, tt.opts.blocks*flacBlock, dec.Frames, "the header keeps the track's length")
		})
	}
}

// TestFLACDamagedHeader covers a seek to a frame whose header is damaged. The frame plays as silence,
// and everything after it plays at its own time to the end of the track.
func TestFLACDamagedHeader(t *testing.T) {
	t.Parallel()

	const (
		blocks = 40
		target = 20
	)

	file, starts := makeFLAC(flacOptions{blocks: blocks, seekTable: true})

	// The byte after the sync code says the block size and the sample rate.
	file[starts[target]+syncSize] ^= 0xff

	stream, err := Open(t.Context(), &fakeFile{contentType: "audio/flac", data: file}, 3*time.Second)
	require.NoError(t, err)
	assert.Equal(t, time.Duration(target*flacBlock)*time.Second/flacRate, stream.Start)

	frames, dec := decodeAll(t, stream, audio.CodecFLAC)
	require.Len(t, frames, (blocks-target)*flacBlock)
	assert.Equal(t, make([][2]float64, flacBlock), frames[:flacBlock])
	assert.InDelta(t, float64((target+1)*flacBlock%30000)/32768, frames[flacBlock][0], 1e-9)
	assert.Equal(t, int64(flacBlock), dec.Damaged.Load())
}

// TestFLACWithoutSeekTable covers a FLAC file with no SEEKTABLE, which cannot be spliced, so its
// source can fall back to a time offset.
func TestFLACWithoutSeekTable(t *testing.T) {
	t.Parallel()

	file, _ := makeFLAC(flacOptions{blocks: 8})

	_, err := Open(t.Context(), &fakeFile{contentType: "audio/flac", data: file}, time.Second)
	require.ErrorIs(t, err, ErrUnspliceable)
}

// TestFLACBadSeekPoint covers a SEEKTABLE whose point is not a frame, which fails the splice rather
// than feed the decoder from the middle of a frame.
func TestFLACBadSeekPoint(t *testing.T) {
	t.Parallel()

	file, _ := makeFLAC(flacOptions{blocks: 8, seekTable: true})

	// The bytes are the sample number of the SEEKTABLE's second entry. The 8 bytes of its frame offset
	// follow, and the test changes the last one.
	table := bytes.Index(file, []byte{0, 0, 0, 0, 0, 0, 0x10, 0})
	require.Positive(t, table)

	file[table+15]++

	_, err := Open(t.Context(), &fakeFile{contentType: "audio/flac", data: file}, 600*time.Millisecond)
	require.ErrorIs(t, err, errBadHeader)
}
