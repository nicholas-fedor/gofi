// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"testing"
	"time"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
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

// encodeFLAC encodes a file of verbatim frames, one for each block, after any extra metadata
// blocks. Each frame's left sample is the sample index, and its right is its negative. It returns
// the file with the offset of each frame from the first.
//
// Parameters:
//   - t: the test.
//   - blocks: how many blocks to encode.
//   - extra: the metadata blocks to add.
//
// Returns:
//   - []byte: the file.
//   - []uint64: the offsets in bytes.
func encodeFLAC(t *testing.T, blocks int, extra []*meta.Block) ([]byte, []uint64) {
	t.Helper()

	info := &meta.StreamInfo{
		BlockSizeMin: flacBlock, BlockSizeMax: flacBlock, SampleRate: flacRate, NChannels: 2, BitsPerSample: 16,
		NSamples: uint64(blocks * flacBlock),
	}

	var out bytes.Buffer

	enc, err := flac.NewEncoder(&out, info, extra...)
	require.NoError(t, err)

	enc.EnablePredictionAnalysis(false)

	dataStart := out.Len()
	offsets := make([]uint64, 0, blocks)

	for block := range blocks {
		offsets = append(offsets, uint64(out.Len()-dataStart))

		left := make([]int32, flacBlock)
		right := make([]int32, flacBlock)

		for i := range flacBlock {
			sample := int32((block*flacBlock + i) % 30000)
			left[i], right[i] = sample, -sample
		}

		err = enc.WriteFrame(&frame.Frame{
			HasFixedBlockSize: true, BlockSize: flacBlock, SampleRate: flacRate, Channels: frame.ChannelsLR,
			BitsPerSample: 16, Num: uint64(block),
			Subframes: []*frame.Subframe{
				{Pred: frame.PredVerbatim, Samples: left, NSamples: flacBlock},
				{Pred: frame.PredVerbatim, Samples: right, NSamples: flacBlock},
			},
		})
		require.NoError(t, err)
	}

	require.NoError(t, enc.Close())

	return out.Bytes(), offsets
}

// makeFLAC returns a test FLAC file and where its frames start.
//
// Parameters:
//   - t: the test.
//   - opts: what to put in the file.
//
// Returns:
//   - []byte: the file.
//   - int64: the offset of the first frame in bytes.
func makeFLAC(t *testing.T, opts flacOptions) ([]byte, int64) {
	t.Helper()

	extra := func(points []meta.SeekPoint) []*meta.Block {
		var blocks []*meta.Block

		if opts.padding > 0 {
			blocks = append(blocks, &meta.Block{
				Type: meta.TypePadding, Length: int64(opts.padding),
			})
		}

		if opts.seekTable {
			blocks = append(blocks, &meta.Block{
				Type: meta.TypeSeekTable, Length: int64(len(points) * seekPointSize),
				Body: &meta.SeekTable{Points: points},
			})
		}

		return blocks
	}

	// A first pass measures the frames, since verbatim frames have the same sizes whatever the
	// metadata.
	_, offsets := encodeFLAC(t, opts.blocks, nil)

	points := make([]meta.SeekPoint, 0, opts.blocks/flacPointEvery+2)
	for block := 0; block < opts.blocks; block += flacPointEvery {
		points = append(points, meta.SeekPoint{
			SampleNum: uint64(block * flacBlock), Offset: offsets[block], NSamples: flacBlock,
		})
	}

	points = append(points, meta.SeekPoint{SampleNum: placeholder, Offset: 0, NSamples: 0})

	file, _ := encodeFLAC(t, opts.blocks, extra(points))
	dataStart := int64(len(file)) - int64(len(mustEncodeFrames(t, opts.blocks)))

	if opts.id3 {
		tag := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x10"), make([]byte, 16)...)
		file = append(tag, file...)
		dataStart += int64(len(tag))
	}

	return file, dataStart
}

// mustEncodeFrames returns the frames alone of a test FLAC file with the requested number of
// blocks.
//
// Parameters:
//   - t: the test.
//   - blocks: how many blocks to encode.
//
// Returns:
//   - []byte: the frames.
func mustEncodeFrames(t *testing.T, blocks int) []byte {
	t.Helper()

	file, offsets := encodeFLAC(t, blocks, nil)

	// The metadata of a file without extra blocks is the signature and STREAMINFO.
	start := len(flacMagic) + blockHeaderSize + streamInfoSize
	require.Equal(t, uint64(0), offsets[0])

	return file[start:]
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

			file, dataStart := makeFLAC(t, tt.opts)
			_, offsets := encodeFLAC(t, tt.opts.blocks, nil)
			fake := &fakeFile{contentType: "audio/flac", data: file}

			stream, err := Open(t.Context(), fake, tt.offset)
			require.NoError(t, err)

			assert.Equal(t, audio.CodecFLAC, stream.Codec)
			assert.Equal(t, time.Duration(tt.block*flacBlock)*time.Second/flacRate, stream.Start)
			assert.Equal(t, time.Duration(tt.opts.blocks*flacBlock)*time.Second/flacRate, stream.Length)

			asked := fake.requests()
			assert.Equal(t, dataStart+int64(offsets[tt.block]), asked[len(asked)-1])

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

	file, dataStart := makeFLAC(t, flacOptions{blocks: blocks, seekTable: true})
	_, offsets := encodeFLAC(t, blocks, nil)

	// The byte after the sync code says the block size and the sample rate.
	file[dataStart+int64(offsets[target])+syncSize] ^= 0xff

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

	file, _ := makeFLAC(t, flacOptions{blocks: 8})

	_, err := Open(t.Context(), &fakeFile{contentType: "audio/flac", data: file}, time.Second)
	require.ErrorIs(t, err, ErrUnspliceable)
}

// TestFLACBadSeekPoint covers a SEEKTABLE whose point is not a frame, which fails the splice rather
// than feed the decoder from the middle of a frame.
func TestFLACBadSeekPoint(t *testing.T) {
	t.Parallel()

	file, _ := makeFLAC(t, flacOptions{blocks: 8, seekTable: true})

	// The bytes are the sample number of the SEEKTABLE's second entry, whose frame offset follows
	// it.
	table := bytes.Index(file, []byte{0, 0, 0, 0, 0, 0, 0x10, 0})
	require.Positive(t, table)

	file[table+seekOffsetAt+7]++

	_, err := Open(t.Context(), &fakeFile{contentType: "audio/flac", data: file}, 600*time.Millisecond)
	require.ErrorIs(t, err, errBadHeader)
}
