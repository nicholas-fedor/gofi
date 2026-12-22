// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/mp3-decoder/container"
	"github.com/nicholas-fedor/mp3-decoder/frame"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// The test MP3 frames are MPEG-1 layer III at 128 kbit/s and 44.1 kHz in mono, without CRC or
// padding. Their zero side information and main data decode to silence.
const (
	// mp3FrameSize is a frame's size, 144 * 128,000 / 44,100 bytes.
	mp3FrameSize = 417
	// mp3BytesPerSecond is 128 kbit/s in bytes.
	mp3BytesPerSecond = 16000
	// mp3InfoAt is where a Xing header goes in a mono MPEG-1 frame.
	mp3InfoAt = 21
	// mp3TagHeaderSize is the size of an ID3v2 tag's header.
	mp3TagHeaderSize = 10
	// mp3XingFlags flags the frame count, the stream size, and the table of contents in a Xing
	// header.
	mp3XingFlags = 0x7
	// mp3TOCSize is the number of entries in a Xing table of contents, one per percent.
	mp3TOCSize = 100
)

// mp3Options shapes a test MP3 file.
type mp3Options struct {
	// toc, when set, gives the first frame a Xing header with this table of contents.
	toc []byte
	// frames is how many frames of audio the file holds.
	frames int
	// declared, when above 0, is the frame count the Xing header gives in place of frames.
	declared uint32
	// tag is the size of an ID3v2 tag in front, or 0 for none.
	tag int
}

// mp3Frame returns one silent frame.
//
// Returns:
//   - []byte: the frame.
func mp3Frame() []byte {
	frame := make([]byte, mp3FrameSize)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})

	return frame
}

// makeMP3 returns a test MP3 file and where its first frame starts.
//
// Parameters:
//   - opts: what to put in the file.
//
// Returns:
//   - []byte: the file.
//   - int64: the offset of the first frame in bytes.
func makeMP3(opts mp3Options) ([]byte, int64) {
	var out bytes.Buffer

	if opts.tag > 0 {
		size := opts.tag - mp3TagHeaderSize
		out.WriteString("ID3\x04\x00\x00")
		out.Write([]byte{byte(size >> 21 & 0x7f), byte(size >> 14 & 0x7f), byte(size >> 7 & 0x7f), byte(size & 0x7f)})
		out.Write(make([]byte, size))
	}

	start := int64(out.Len())

	if opts.toc != nil {
		first := mp3Frame()
		copy(first[mp3InfoAt:], "Xing")
		binary.BigEndian.PutUint32(first[mp3InfoAt+4:], mp3XingFlags)
		binary.BigEndian.PutUint32(first[mp3InfoAt+8:], cmp.Or(opts.declared, uint32(opts.frames)))
		binary.BigEndian.PutUint32(first[mp3InfoAt+12:], uint32((opts.frames+1)*mp3FrameSize))
		copy(first[mp3InfoAt+16:], opts.toc)
		out.Write(first)
	}

	for range opts.frames {
		out.Write(mp3Frame())
	}

	return out.Bytes(), start
}

// TestMP3 covers splicing an MP3 file:
//   - the bitrate of a constant-bitrate file, or the table of contents of a variable-bitrate one,
//     gives the byte.
//   - A Xing frame count of 2^32-1 still reads the table of contents at the offset's share of that
//     length, about 3.6 years.
//   - the range starts as many frames before the offset as the decoder needs to refill its state,
//     which is 9 for these frames.
//   - the stream starts one frame earlier still, for the caller to drop.
//   - the length is left to the metadata.
//   - the stream decodes.
func TestMP3(t *testing.T) {
	t.Parallel()

	// skewed puts the first half of the track in the first quarter of the file.
	skewed := make([]byte, mp3TOCSize)
	for i := range skewed {
		skewed[i] = byte(i * 64 / 50)
		if i >= 50 {
			skewed[i] = byte(64 + (i-50)*192/50)
		}
	}

	// linear spreads the track evenly over the file.
	linear := make([]byte, mp3TOCSize)
	for i := range linear {
		linear[i] = byte(i * 256 / mp3TOCSize)
	}

	frameTime := time.Duration(1152) * time.Second / 44100

	head, ok := frame.Parse(mp3Frame())
	require.True(t, ok)

	// preroll is how far before each offset the range starts. Each offset below is the time of
	// the expected byte plus the preroll.
	preroll := time.Duration(head.Preroll()) * frameTime
	require.Equal(t, 9*frameTime, preroll)

	tests := []struct {
		// name names the case.
		name string
		// opts shapes the file.
		opts mp3Options
		// offset is where to start.
		offset time.Duration
		// want is the byte offset from the first frame asked for.
		want int64
	}{
		{
			name: "constant bitrate", opts: mp3Options{frames: 1000}, offset: 10*time.Second + preroll,
			want: 10 * mp3BytesPerSecond,
		},
		{
			name: "tag past the head", opts: mp3Options{frames: 1000, tag: 100 << 10}, offset: 10*time.Second + preroll,
			want: 10 * mp3BytesPerSecond,
		},
		{
			name: "table of contents", opts: mp3Options{frames: 1000, toc: skewed},
			offset: 1000*frameTime/4 + preroll, want: 32 * 1001 * mp3FrameSize / 256,
		},
		{
			// 10 hours is 0.032% of the declared length. The table of contents puts that share 104
			// bytes into the stream, inside its first frame.
			name: "huge frame count", opts: mp3Options{frames: 1000, toc: linear, declared: 1<<32 - 1},
			offset: 10*time.Hour + preroll, want: 104,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			file, start := makeMP3(tt.opts)
			fake := &fakeFile{contentType: "audio/mpeg", data: file}

			stream, err := Open(t.Context(), fake, tt.offset)
			require.NoError(t, err)

			assert.Equal(t, audio.CodecMP3, stream.Codec)
			assert.Equal(t, tt.offset-preroll-frameTime, stream.Start)
			assert.Zero(t, stream.Length)

			asked := fake.requests()
			assert.InDelta(t, start+tt.want, asked[len(asked)-1], 1)

			frames, _ := decodeAll(t, stream, audio.CodecMP3)
			assert.NotEmpty(t, frames)
		})
	}
}

// TestMP3Exact covers splicing a LAME file near its end.
//
// The samples the caller drops, from the plan's start to the offset, cover the frames the decoder
// needs to refill its bit reservoir and filterbanks. Every sample heard after them is then the
// file's decoded from its start, bit for bit.
func TestMP3Exact(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "audio", "testdata", "vbr-art.mp3"))
	require.NoError(t, err)

	tag := container.ID3v2Size(data)
	at, first, ok := frame.Find(data[tag:], nil)
	require.True(t, ok)

	_, tagged := container.ParseInfo(first, data[tag+at:])
	require.True(t, tagged, "the first frame is not an Info frame")

	// The frames after the whole file's Info frame decode with no samples left out. The spliced
	// stream has no Info frame and decodes the same.
	audioAt := tag + at + first.Size()
	whole, _ := decodeAll(t, &audio.Stream{Body: io.NopCloser(bytes.NewReader(data[audioAt:]))}, audio.CodecMP3)

	samples := first.Samples()
	frameTime, _ := audio.FrameTime(int64(samples), first.SampleRate)
	offset := time.Duration(len(whole)/samples-3) * frameTime

	stream, err := Open(t.Context(), &fakeFile{contentType: "audio/mpeg", data: data}, offset)
	require.NoError(t, err)

	spliced, _ := decodeAll(t, stream, audio.CodecMP3)
	dropped := audio.FrameCount(offset-stream.Start, first.SampleRate)

	require.Less(t, dropped, len(spliced), "the caller drops the whole splice")
	assert.GreaterOrEqual(t, dropped, first.Preroll()*samples, "the caller drops fewer frames than the refill")

	// Since the range starts at a frame, the spliced samples match the whole file's from that
	// frame's first sample.
	start := len(whole) - len(spliced)
	require.Zero(t, start%samples, "the splice does not start at a frame")
	assert.True(t, slices.Equal(whole[start+dropped:], spliced[dropped:]), "the samples heard after the drop differ")
}

// TestMP2Exact covers splicing a Layer II file near its end, from a server that sends it as
// "application/octet-stream".
//
// Only its first frame says it is MPEG audio. A Layer II frame reaches back only through the
// synthesis filterbank, which is 1 frame. Every sample heard after the samples the caller drops is
// the file's decoded from its start, bit for bit.
func TestMP2Exact(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "audio", "testdata", "mp2-44k.mp2"))
	require.NoError(t, err)

	first, ok := frame.Parse(data)
	require.True(t, ok)
	require.Equal(t, frame.Layer2, first.Layer)

	whole, _ := decodeAll(t, &audio.Stream{Body: io.NopCloser(bytes.NewReader(data))}, audio.CodecMP2)

	samples := first.Samples()
	frameTime, _ := audio.FrameTime(int64(samples), first.SampleRate)
	offset := time.Duration(len(whole)/samples-3) * frameTime

	stream, err := Open(t.Context(), &fakeFile{contentType: "application/octet-stream", data: data}, offset)
	require.NoError(t, err)

	spliced, _ := decodeAll(t, stream, stream.Codec)
	dropped := audio.FrameCount(offset-stream.Start, first.SampleRate)

	require.Less(t, dropped, len(spliced), "the caller drops the whole splice")
	assert.GreaterOrEqual(t, dropped, first.Preroll()*samples, "the caller drops fewer frames than the refill")

	start := len(whole) - len(spliced)
	require.Zero(t, start%samples, "the splice does not start at a frame")
	assert.True(t, slices.Equal(whole[start+dropped:], spliced[dropped:]), "the samples heard after the drop differ")
}

// TestMP3Align covers starting a range at a frame:
//   - a range that starts mid-frame skips to the next frame.
//   - a header the next frame does not confirm is passed over.
//   - a range with no frame fails.
func TestMP3Align(t *testing.T) {
	t.Parallel()

	first, ok := frame.Parse(mp3Frame())
	require.True(t, ok)

	frames := bytes.Repeat(mp3Frame(), 10)

	t.Run("mid-frame", func(t *testing.T) {
		t.Parallel()

		aligned, err := mp3Align(first)(bytes.NewReader(frames[100:]))
		require.NoError(t, err)

		got := make([]byte, 4)
		_, err = aligned.Read(got)
		require.NoError(t, err)
		assert.Equal(t, []byte{0xff, 0xfb, 0x90, 0xc0}, got)
	})

	t.Run("false sync", func(t *testing.T) {
		t.Parallel()

		// A header by chance, 10 bytes before a real frame, whose length points into nothing.
		fake := append([]byte{0xff, 0xfb, 0x90, 0xc0}, make([]byte, 6)...)

		aligned, err := mp3Align(first)(bytes.NewReader(append(fake, frames...)))
		require.NoError(t, err)

		got, err := io.ReadAll(aligned)
		require.NoError(t, err)
		assert.Equal(t, frames, got, "the range starts at the real frame")
	})

	t.Run("no frame", func(t *testing.T) {
		t.Parallel()

		_, err := mp3Align(first)(bytes.NewReader(make([]byte, 2*syncWindow)))
		require.ErrorIs(t, err, errBadHeader)
	})
}

// TestOpenRefuses covers files a splice cannot open:
//   - a server that sends the whole file in place of a range.
//   - a format that cannot be spliced.
//   - MP3 audio without a frame.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()

	mp3, _ := makeMP3(mp3Options{frames: 10})

	tests := []struct {
		// name names the case.
		name string
		// fake is the file.
		fake *fakeFile
		// want is the error.
		want error
	}{
		{name: "no ranges", fake: &fakeFile{contentType: "audio/mpeg", data: mp3, whole: true}, want: httpx.ErrNoRanges},
		{name: "ogg", fake: &fakeFile{contentType: "audio/ogg", data: []byte("OggS\x00\x02rest of the page")}, want: ErrUnspliceable},
		{name: "no frame", fake: &fakeFile{contentType: "audio/mpeg", data: make([]byte, 1000)}, want: errBadHeader},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Open(t.Context(), tt.fake, time.Second)
			require.ErrorIs(t, err, tt.want)
		})
	}
}
