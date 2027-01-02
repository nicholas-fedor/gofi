// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
	"github.com/nicholas-fedor/gofi/internal/audio/header"

	"github.com/nicholas-fedor/flac-decoder"
	"github.com/nicholas-fedor/flac-decoder/frame"
	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// flacBlock is the block size of the FLAC fixtures, whose 22,050 samples take five whole frames and
// a shorter sixth one.
const flacBlock = 4096

// flacLength is how many samples the FLAC fixtures have.
const flacLength = 22_050

// oddRead is a read size in frames that makes reads end partway through blocks.
const oddRead = 777

// errFLACSource is the failure of a source in TestFLACReadFailure.
var errFLACSource = errors.New("connection reset")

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

	src := bytes.NewReader(data)

	_, err := metadata.Read(src)
	require.NoError(t, err)

	start := len(data) - src.Len()
	offsets := []int64{int64(start)}

	for {
		size, ok := frame.Size(data[start:])
		if !ok {
			require.True(t, frame.CheckCRC(data[start:]), "the last frame is whole")

			return append(offsets, int64(len(data)))
		}

		start += size
		offsets = append(offsets, int64(start))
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

	whole := drainAll(openFLAC(t, intact).Stream, oddRead)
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
		"last frame cut short": {damage: func(data []byte) []byte {
			return data[:offsets[5]+30]
		}, silent: []int{5}},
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
			assert.Equal(t, want, drainAll(dec.Stream, oddRead))
			require.NoError(t, dec.Stream.Err())
			assert.Equal(t, int64(silent), dec.Damaged.Load())
			assert.Equal(t, time.Duration(silent)*time.Second/44_100, dec.DamagedTime())
			assert.Equal(t, flacLength, dec.Stream.Position())

			live, err := Decode(t.Context(), streamOnly{Reader: iotest.HalfReader(bytes.NewReader(data))}, audio.CodecFLAC)
			require.NoError(t, err)
			assert.Equal(t, want, drainAll(live.Stream, oddRead), "a stream that cannot seek plays the same")

			for _, target := range []int{0, 1, flacBlock, 2*flacBlock - 1, 2*flacBlock + 5, 21_000, flacLength - 1, flacLength} {
				require.NoError(t, dec.Stream.Seek(target))
				assert.Equal(t, target, dec.Stream.Position())
				assert.Equal(t, want[target:], append([][2]float64{}, drainAll(dec.Stream, oddRead)...), "from sample %d", target)
			}
		})
	}
}

// longFLAC returns a mono FLAC file of whole blocks at 44.1 kHz, in which each sample is told apart
// from its neighbors, and where each block starts.
//
// Parameters:
//   - blocks: how many blocks the file has.
//   - extra: the metadata blocks after STREAMINFO.
//
// Returns:
//   - []byte: the file.
//   - []int: the offset of each block in bytes.
func longFLAC(blocks int, extra ...flactest.Block) ([]byte, []int) {
	made := flactest.File{
		Sample:   func(index, _ int) int16 { return int16(index%30_000 + 1) },
		Metadata: extra, Rate: 44_100, Channels: 1, BlockSize: flacBlock, Samples: blocks * flacBlock,
	}

	return made.Encode()
}

// spliceFLAC returns a FLAC file as a stream that starts at one of its blocks. In front of it are the
// file's STREAMINFO block and a seek table of one block.
//
// Parameters:
//   - file: the file, from longFLAC.
//   - starts: where each block of the file starts.
//   - named: the block the seek table names.
//   - block: the block the stream starts at.
//
// Returns:
//   - []byte: the stream.
func spliceFLAC(file []byte, starts []int, named, block int) []byte {
	table := flactest.SeekTable(metadata.SeekPoint{
		Sample: int64(named * flacBlock), Offset: 0, BlockSize: flacBlock,
	})
	head, headStarts := longFLAC(len(starts), table)

	return append(head[:headStarts[0]:headStarts[0]], file[starts[block]:]...)
}

// TestFLACSeekLongFile covers seeks in a file long enough to be searched by halves, with a run of
// damaged blocks in its middle and one at its start.
func TestFLACSeekLongFile(t *testing.T) {
	t.Parallel()

	const blocks = 100

	data, starts := longFLAC(blocks)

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

// TestFLACLongDamage covers more than five seconds of damaged frames in a row, in a file and in a stream.
// Silence takes their place, and the audio after them plays at its own time. A seek among them plays the
// rest of the silence.
func TestFLACLongDamage(t *testing.T) {
	t.Parallel()

	const (
		blocks = 200
		first  = 40
		end    = 140
		target = 50*flacBlock + 7
	)

	data, starts := longFLAC(blocks)
	want := drainAll(openFLAC(t, data).Stream, oddRead)

	for block := first; block < end; block++ {
		data[starts[block]+100] ^= 0xff
	}

	clear(want[first*flacBlock : end*flacBlock])

	file := openFLAC(t, data)

	stream, err := Decode(t.Context(), streamOnly{Reader: bytes.NewReader(data)}, audio.CodecFLAC)
	require.NoError(t, err)

	for _, dec := range []*Decoded{file, stream} {
		assert.Equal(t, want, drainAll(dec.Stream, oddRead))
		require.NoError(t, dec.Stream.Err())
		assert.Equal(t, blocks*flacBlock, dec.Stream.Position())
		assert.Equal(t, int64((end-first)*flacBlock), dec.Damaged.Load())
	}

	require.NoError(t, file.Stream.Seek(target))
	assert.Equal(t, target, file.Stream.Position())
	assert.Equal(t, want[target:], drainAll(file.Stream, oddRead))
}

// TestFLACFileStart covers files whose first whole frame lies more than five seconds into the track. Silence
// takes the place of damaged frames before it. A file cut from the middle of a track plays from its first
// frame, also after a seek to the track's start.
func TestFLACFileStart(t *testing.T) {
	t.Parallel()

	const (
		blocks = 70
		start  = 60
	)

	data, starts := longFLAC(blocks)
	want := drainAll(openFLAC(t, data).Stream, oddRead)
	cut := append(bytes.Clone(data[:starts[0]]), data[starts[start]:]...)

	for block := range start {
		data[starts[block]+100] ^= 0xff
	}

	clear(want[:start*flacBlock])

	for name, tt := range map[string]struct {
		file   []byte
		starts int
	}{
		"damaged": {file: data, starts: 0},
		"cut":     {file: cut, starts: start * flacBlock},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dec := openFLAC(t, tt.file)

			assert.Equal(t, tt.starts, dec.Stream.Position())
			assert.Equal(t, want[tt.starts:], drainAll(dec.Stream, oddRead))

			require.NoError(t, dec.Stream.Seek(0))
			assert.Equal(t, tt.starts, dec.Stream.Position())
			assert.Equal(t, want[tt.starts:], drainAll(dec.Stream, oddRead))
			require.NoError(t, dec.Stream.Err())
		})
	}
}

// TestFLACTruncated covers a file cut short. It plays what it has and then fails, since the rest of
// the track is missing. Its length is that of what it has.
func TestFLACTruncated(t *testing.T) {
	t.Parallel()

	intact := fixture(t, "s16-44k-stereo.flac")
	offsets := frameOffsets(t, intact)

	dec := openFLAC(t, intact[:offsets[2]+30])
	assert.Equal(t, 3*flacBlock, dec.Frames)

	assert.Len(t, drainAll(dec.Stream, oddRead), 3*flacBlock, "the frame cut short plays as silence")
	require.ErrorIs(t, dec.Stream.Err(), io.ErrUnexpectedEOF)

	require.ErrorIs(t, dec.Stream.Seek(4*flacBlock), flac.ErrOutOfRange)
	require.NoError(t, dec.Stream.Seek(flacBlock), "the part that is there still seeks")
	require.NoError(t, dec.Stream.Err())
}

// TestFLACMiddle covers a stream that starts partway through a track, as after a seek. It plays from
// the block it starts at to the track's end, with silence only in place of damaged frames.
func TestFLACMiddle(t *testing.T) {
	t.Parallel()

	const blocks = 70

	intact, starts := longFLAC(blocks)
	whole := drainAll(openFLAC(t, intact).Stream, oddRead)

	for _, start := range []int{4, 60} {
		for name, damaged := range map[string][]int{
			"intact": nil, "first frame damaged": {start}, "later frame damaged": {start + 2},
		} {
			t.Run(fmt.Sprintf("block %d, %s", start, name), func(t *testing.T) {
				t.Parallel()

				data := bytes.Clone(intact)
				want := append([][2]float64(nil), whole...)

				for _, block := range damaged {
					data[starts[block]+100] ^= 0xff
					clear(want[block*flacBlock : (block+1)*flacBlock])
				}

				src := streamOnly{Reader: bytes.NewReader(spliceFLAC(data, starts, start, start))}

				live, err := Decode(t.Context(), src, audio.CodecFLAC)
				require.NoError(t, err)
				assert.Equal(t, start*flacBlock, live.Stream.Position())
				assert.Equal(t, blocks*flacBlock, live.Frames, "the length is that of the whole track")
				assert.Equal(t, want[start*flacBlock:], drainAll(live.Stream, oddRead))
				require.NoError(t, live.Stream.Err())
				assert.Equal(t, blocks*flacBlock, live.Stream.Position())
				assert.Equal(t, int64(len(damaged)*flacBlock), live.Damaged.Load())
			})
		}
	}
}

// TestFLACLostStart covers a stream that lacks the blocks from the one its seek table names to its first
// whole frame. It plays from that frame, and what is missing gets no silence.
func TestFLACLostStart(t *testing.T) {
	t.Parallel()

	const (
		blocks = 70
		start  = 60
	)

	data, starts := longFLAC(blocks)
	src := streamOnly{Reader: bytes.NewReader(spliceFLAC(data, starts, 1, start))}

	dec, err := Decode(t.Context(), src, audio.CodecFLAC)
	require.NoError(t, err)
	assert.Equal(t, start*flacBlock, dec.Stream.Position())
	assert.Len(t, drainAll(dec.Stream, oddRead), (blocks-start)*flacBlock)
	assert.Zero(t, dec.DamagedTime())
}

// TestFLACJoined covers a FLAC stream with no length joined soon after its start, as from an internet
// radio station. It plays from its first frame, with no silence before it.
func TestFLACJoined(t *testing.T) {
	t.Parallel()

	const (
		start = 4
		// samplesAt is where the low 32 bits of the length start in the file. The top 4 are 0 here.
		samplesAt = 22
	)

	data, starts := longFLAC(10)
	want := drainAll(openFLAC(t, data).Stream, oddRead)
	joined := append(bytes.Clone(data[:starts[0]]), data[starts[start]:]...)

	clear(joined[samplesAt : samplesAt+4])

	dec, err := Decode(t.Context(), streamOnly{Reader: bytes.NewReader(joined)}, audio.CodecFLAC)
	require.NoError(t, err)
	assert.Zero(t, dec.Frames)
	assert.Equal(t, start*flacBlock, dec.Stream.Position())
	assert.Equal(t, want[start*flacBlock:], drainAll(dec.Stream, oddRead))
	require.NoError(t, dec.Stream.Err())
	assert.Zero(t, dec.DamagedTime())
}

// TestFLACFollowed covers a file in which another stream follows, in the same format or in another one.
// The file has the length of its first stream and ends there. It still seeks after that.
func TestFLACFollowed(t *testing.T) {
	t.Parallel()

	first, _ := longFLAC(3)
	want := drainAll(openFLAC(t, first).Stream, oddRead)

	for name, second := range map[string][]byte{
		"same format": first, "another format": fixture(t, "s24-96k-stereo.flac"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dec := openFLAC(t, append(bytes.Clone(first), second...))
			assert.Equal(t, len(want), dec.Frames)

			for _, target := range []int{0, flacBlock, len(want)} {
				require.NoError(t, dec.Stream.Seek(target))
				assert.Equal(t, want[target:], append([][2]float64{}, drainAll(dec.Stream, oddRead)...))
				assert.Equal(t, len(want), dec.Stream.Position())
				assert.Empty(t, drainAll(dec.Stream, oddRead), "the end stays the end")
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

	assert.Len(t, drainAll(dec.Stream, oddRead), 2*flacBlock)
	require.ErrorIs(t, dec.Stream.Err(), errFLACSource)
	assert.Zero(t, dec.DamagedTime())
	require.ErrorIs(t, dec.Stream.Seek(1), flac.ErrNotSeekable)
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

// TestOggFLAC covers a FLAC file in Ogg. It plays the same samples as FLAC in its own container, has a
// length, and seeks.
func TestOggFLAC(t *testing.T) {
	t.Parallel()

	src := &trackingCloser{Reader: bytes.NewReader(fixture(t, "flac-44k.oga")), closed: 0}
	want := drainAll(openFLAC(t, fixture(t, "s16-44k-stereo.flac")).Stream, oddRead)

	dec, err := Open(t.Context(), Input{Body: src, Path: "", Codec: audio.CodecOgg, Rate: 0}, nil)
	require.NoError(t, err)
	assert.True(t, dec.Seekable)
	assert.Equal(t, flacLength, dec.Frames)
	assert.Equal(t, want, drainAll(dec.Stream, oddRead))

	const target = 9000

	require.NoError(t, dec.Stream.Seek(target))
	assert.Equal(t, target, dec.Stream.Position())
	assert.Equal(t, want[target:], drainAll(dec.Stream, oddRead))
	require.NoError(t, dec.Stream.Err())
}

// TestOggFLACJoined covers an Ogg FLAC stream joined partway through a song, as from an internet radio
// station. It plays from its first whole frame, with no silence before it.
func TestOggFLACJoined(t *testing.T) {
	t.Parallel()

	data := fixture(t, "flac-44k.oga")
	want := drainAll(openFLAC(t, fixture(t, "s16-44k-stereo.flac")).Stream, oddRead)

	var pages []int

	for at := 0; at < len(data); {
		page, ok := header.ParseOggPage(data[at:])
		require.True(t, ok)

		pages = append(pages, at)
		at += page.Length
	}

	// The first two pages are the metadata, and the stream lacks the one after them.
	require.Greater(t, len(pages), 3)

	joined := append(bytes.Clone(data[:pages[2]]), data[pages[3]:]...)
	src := streamOnly{Reader: bytes.NewReader(joined)}

	dec, err := Open(t.Context(), Input{Body: src, Path: "", Codec: audio.CodecOgg, Rate: 0}, nil)
	require.NoError(t, err)

	start := dec.Stream.Position()
	assert.Positive(t, start)
	assert.Equal(t, want[start:], drainAll(dec.Stream, oddRead))
	assert.Zero(t, dec.DamagedTime())
}
