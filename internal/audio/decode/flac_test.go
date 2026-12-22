// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// flacBlock is the block size of the FLAC fixtures, whose 22,050 samples take five whole frames and
// a shorter sixth one.
const flacBlock = 4096

// flacLength is how many samples the FLAC fixtures have.
const flacLength = 22_050

// errFLACSource is the failure of a source in TestFLACReadFailure.
var errFLACSource = errors.New("connection reset")

// playAll streams to the end and returns the audio.
//
// Parameters:
//   - stream: the stream.
//
// Returns:
//   - [][2]float64: the frames.
func playAll(stream beep.Streamer) [][2]float64 {
	var played [][2]float64

	// An odd size, so reads end partway through frames.
	buf := make([][2]float64, 777)

	for {
		n, ok := stream.Stream(buf)

		played = append(played, buf[:n]...)

		if !ok {
			return played
		}
	}
}

// openFLAC decodes a FLAC file held in memory.
//
// Parameters:
//   - t: the test.
//   - data: the FLAC file.
//
// Returns:
//   - *Decoded: the decoder.
func openFLAC(t *testing.T, data []byte) *Decoded {
	t.Helper()

	dec, err := Decode(t.Context(), &trackingCloser{Reader: bytes.NewReader(data), closed: 0}, audio.CodecFLAC)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	return dec
}

// frameOffsets returns where each frame of an intact FLAC file starts, and the file's size last.
//
// Parameters:
//   - t: the test.
//   - data: the FLAC file.
//
// Returns:
//   - []int64: the offsets in bytes.
func frameOffsets(t *testing.T, data []byte) []int64 {
	t.Helper()

	frames, err := openFlacFrames(bytes.NewReader(data))
	require.NoError(t, err)

	var offsets []int64

	for {
		next, err := frames.next(0, true)
		if errors.Is(err, io.EOF) {
			return append(offsets, int64(len(data)))
		}

		require.NoError(t, err)

		offsets = append(offsets, next.offset)
	}
}

// TestFLACDamage covers playing a FLAC file with damaged frames, from a file and from a stream.
// Silence takes the place of each damaged frame, and everything else plays unchanged at its own
// time.
func TestFLACDamage(t *testing.T) {
	t.Parallel()

	intact := fixture(t, "s16-44k-stereo.flac")
	offsets := frameOffsets(t, intact)
	require.Len(t, offsets, 7, "six frames and the end")

	whole := playAll(openFLAC(t, intact).Stream)
	require.Len(t, whole, flacLength)

	// flip damages a byte in the middle of a frame.
	flip := func(frames ...int) func([]byte) []byte {
		return func(data []byte) []byte {
			for _, at := range frames {
				data[(offsets[at]+offsets[at+1])/2] ^= 0xff
			}

			return data
		}
	}

	// tests lists each kind of damage and the frames it silences.
	tests := map[string]struct {
		damage func(data []byte) []byte
		silent []int
	}{
		"none":           {damage: flip(), silent: nil},
		"first frame":    {damage: flip(0), silent: []int{0}},
		"middle frame":   {damage: flip(2), silent: []int{2}},
		"two in a row":   {damage: flip(2, 3), silent: []int{2, 3}},
		"two apart":      {damage: flip(1, 4), silent: []int{1, 4}},
		"last frame":     {damage: flip(5), silent: []int{5}},
		"frame's header": {damage: func(data []byte) []byte { data[offsets[2]+2] ^= 0xff; return data }, silent: []int{2}},
		"sync code":      {damage: func(data []byte) []byte { data[offsets[2]] = 0; return data }, silent: []int{2}},
		"zeros over frame": {damage: func(data []byte) []byte {
			clear(data[offsets[2]:offsets[3]])

			return data
		}, silent: []int{2}},
		"frame cut out": {damage: func(data []byte) []byte {
			return append(data[:offsets[2]+40], data[offsets[3]:]...)
		}, silent: []int{2}},
		"junk between frames": {damage: func(data []byte) []byte {
			return append(data[:offsets[3]:offsets[3]], append([]byte("\xff\xf8junk\xff"), data[offsets[3]:]...)...)
		}, silent: nil},
		"junk at the end": {damage: func(data []byte) []byte {
			return append(data, "TAG a tag at the end"...)
		}, silent: nil},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := tt.damage(bytes.Clone(intact))
			want := append([][2]float64(nil), whole...)
			silent := 0

			for _, at := range tt.silent {
				gone := want[at*flacBlock : min((at+1)*flacBlock, flacLength)]
				clear(gone)

				silent += len(gone)
			}

			dec := openFLAC(t, data)
			assert.Equal(t, want, playAll(dec.Stream))
			require.NoError(t, dec.Stream.Err())
			assert.Equal(t, int64(silent), dec.Damaged.Load())
			assert.Equal(t, time.Duration(silent)*time.Second/44_100, dec.DamagedTime())
			assert.Equal(t, flacLength, dec.Stream.Position())

			live, err := Decode(t.Context(), streamOnly{Reader: iotest.HalfReader(bytes.NewReader(data))}, audio.CodecFLAC)
			require.NoError(t, err)
			assert.Equal(t, want, playAll(live.Stream), "a stream that cannot seek plays the same")

			for _, target := range []int{0, 1, flacBlock, 2*flacBlock - 1, 2*flacBlock + 5, 21_000, flacLength - 1, flacLength} {
				require.NoError(t, dec.Stream.Seek(target))
				assert.Equal(t, target, dec.Stream.Position())
				assert.Equal(t, want[target:], append([][2]float64{}, playAll(dec.Stream)...), "from sample %d", target)
			}
		})
	}
}

// longFLAC encodes a FLAC file of whole uncompressed blocks, in which each sample is told apart from
// its neighbors, and returns it with where each block starts.
//
// Parameters:
//   - t: the test.
//   - blocks: how many blocks to encode.
//
// Returns:
//   - []byte: the file.
//   - []int: the offset of each block in bytes.
func longFLAC(t *testing.T, blocks int) ([]byte, []int) {
	t.Helper()

	out := &bytes.Buffer{}

	enc, err := flac.NewEncoder(out, &meta.StreamInfo{
		BlockSizeMin: flacBlock, BlockSizeMax: flacBlock, SampleRate: 44_100, NChannels: 1, BitsPerSample: 16,
		NSamples: uint64(blocks * flacBlock),
	})
	require.NoError(t, err)

	enc.EnablePredictionAnalysis(false)

	starts := make([]int, 0, blocks)

	for block := range blocks {
		starts = append(starts, out.Len())
		samples := make([]int32, flacBlock)

		for i := range samples {
			samples[i] = int32((block*flacBlock+i)%30_000 + 1)
		}

		require.NoError(t, enc.WriteFrame(&frame.Frame{
			HasFixedBlockSize: true, BlockSize: flacBlock, SampleRate: 44_100, Channels: frame.ChannelsMono,
			BitsPerSample: 16, Num: uint64(block),
			Subframes: []*frame.Subframe{{
				Pred: frame.PredVerbatim, Samples: samples, NSamples: flacBlock,
			}},
		}))
	}

	require.NoError(t, enc.Close())

	return out.Bytes(), starts
}

// TestFLACSeekLongFile covers seeks in a file long enough to be searched by halves, with a run of
// damaged blocks in its middle and one at its start.
func TestFLACSeekLongFile(t *testing.T) {
	t.Parallel()

	const blocks = 100

	data, starts := longFLAC(t, blocks)
	require.Greater(t, len(data), 8*flacSeekSpan)

	damaged := map[int]bool{0: true}
	for block := 40; block < 60; block++ {
		damaged[block] = true
	}

	for block := range damaged {
		data[starts[block]+100] ^= 0xff
	}

	dec := openFLAC(t, data)

	for block := range blocks {
		for _, within := range []int{0, 1, flacBlock - 1} {
			target := block*flacBlock + within
			require.NoError(t, dec.Stream.Seek(target))
			require.Equal(t, target, dec.Stream.Position())

			var got [1][2]float64

			filled, ok := dec.Stream.Stream(got[:])
			require.True(t, ok)
			require.Equal(t, 1, filled)

			want := 0.0
			if !damaged[block] {
				want = float64(target%30_000+1) / (1 << 15)
			}

			require.InDelta(t, want, got[0][0], 0, "sample %d", target)
		}
	}
}

// TestFLACTruncated covers a file cut short. It plays what it has and then fails, since the rest of
// the track is missing.
func TestFLACTruncated(t *testing.T) {
	t.Parallel()

	intact := fixture(t, "s16-44k-stereo.flac")
	offsets := frameOffsets(t, intact)

	dec := openFLAC(t, intact[:offsets[2]+30])

	assert.Len(t, playAll(dec.Stream), 3*flacBlock, "the frame cut short plays as silence")
	require.ErrorIs(t, dec.Stream.Err(), io.ErrUnexpectedEOF)

	require.ErrorIs(t, dec.Stream.Seek(4*flacBlock), io.ErrUnexpectedEOF)
	require.NoError(t, dec.Stream.Seek(flacBlock), "the part that is there still seeks")
	require.NoError(t, dec.Stream.Err())
}

// TestFLACMiddle covers audio that starts partway through a track, such as a stream after a seek. It
// plays from its first frame to the track's end, with silence only in place of damaged frames.
func TestFLACMiddle(t *testing.T) {
	t.Parallel()

	const (
		blocks = 10
		start  = 4
	)

	intact, starts := longFLAC(t, blocks)
	whole := playAll(openFLAC(t, intact).Stream)

	tests := map[string][]int{"intact": nil, "first frame damaged": {start}, "later frame damaged": {start + 2}}

	for name, damaged := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := bytes.Clone(intact)
			want := append([][2]float64(nil), whole...)

			for _, block := range damaged {
				data[starts[block]+100] ^= 0xff
				clear(want[block*flacBlock : (block+1)*flacBlock])
			}

			data = append(data[:starts[0]:starts[0]], data[starts[start]:]...)

			live, err := Decode(t.Context(), streamOnly{Reader: bytes.NewReader(data)}, audio.CodecFLAC)
			require.NoError(t, err)
			assert.Equal(t, start*flacBlock, live.Stream.Position())
			assert.Equal(t, want[start*flacBlock:], playAll(live.Stream))
			require.NoError(t, live.Stream.Err())
			assert.Equal(t, blocks*flacBlock, live.Stream.Position())

			dec := openFLAC(t, data)

			for _, target := range []int{start * flacBlock, (start+3)*flacBlock + 5} {
				require.NoError(t, dec.Stream.Seek(target))
				assert.Equal(t, target, dec.Stream.Position())
				assert.Equal(t, want[target:], playAll(dec.Stream), "from sample %d", target)
				require.NoError(t, dec.Stream.Err())
			}
		})
	}
}

// TestFLACReadFailure covers a source that fails while it plays, which ends the track with the
// source's failure rather than as damage.
func TestFLACReadFailure(t *testing.T) {
	t.Parallel()

	intact := fixture(t, "s16-44k-stereo.flac")
	offsets := frameOffsets(t, intact)
	src := io.MultiReader(bytes.NewReader(intact[:offsets[2]]), iotest.ErrReader(errFLACSource))

	dec, err := Decode(t.Context(), streamOnly{Reader: src}, audio.CodecFLAC)
	require.NoError(t, err)

	assert.Len(t, playAll(dec.Stream), 2*flacBlock)
	require.ErrorIs(t, dec.Stream.Err(), errFLACSource)
	assert.Zero(t, dec.DamagedTime())
	require.ErrorIs(t, dec.Stream.Seek(1), audio.ErrNotSeekable)
}

// TestFLACNoAudio covers a file whose metadata reads but which has no intact frame.
func TestFLACNoAudio(t *testing.T) {
	t.Parallel()

	intact := fixture(t, "s16-44k-stereo.flac")
	offsets := frameOffsets(t, intact)
	clear(intact[offsets[0]:])

	src := &trackingCloser{Reader: bytes.NewReader(intact), closed: 0}

	_, err := Decode(t.Context(), src, audio.CodecFLAC)
	require.Error(t, err)
	assert.Positive(t, src.closed)
}
