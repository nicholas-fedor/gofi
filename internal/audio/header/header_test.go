// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingReader is an [io.ReaderAt] over bytes that counts the bytes asked of it, so tests can
// check a probe stays within its budget.
type countingReader struct {
	// data is the file.
	data *bytes.Reader
	// asked is the total length of the buffers passed to ReadAt.
	asked int
}

// failingReader is an [io.ReaderAt] whose every read fails with err.
type failingReader struct {
	// err is the read failure.
	err error
}

// failAfter is an [io.ReaderAt] over bytes whose reads fail as a disk failure once it has
// served a number of them.
type failAfter struct {
	// data is the file.
	data *bytes.Reader
	// reads is how many more reads succeed.
	reads int
}

// errDisk stands for a read failure of the disk.
var errDisk = errors.New("disk failure")

// ReadAt reads from the bytes and counts the request.
func (r *countingReader) ReadAt(p []byte, off int64) (int, error) {
	r.asked += len(p)

	return r.data.ReadAt(p, off)
}

// ReadAt fails.
func (r failingReader) ReadAt([]byte, int64) (int, error) {
	return 0, r.err
}

// ReadAt reads from the bytes until the reads run out, then fails.
func (r *failAfter) ReadAt(p []byte, off int64) (int, error) {
	if r.reads == 0 {
		return 0, errDisk
	}

	r.reads--

	return r.data.ReadAt(p, off)
}

// newCounting returns a counting reader over data.
func newCounting(data []byte) *countingReader {
	return &countingReader{data: bytes.NewReader(data), asked: 0}
}

// fixture returns the bytes of an audio fixture shared with the audio package.
func fixture(tb testing.TB, name string) []byte {
	tb.Helper()

	data, err := os.ReadFile(filepath.Join("..", "testdata", name))
	require.NoError(tb, err)

	return data
}

// probeBytes probes data and checks the probe asked for no more than 8 KiB.
func probeBytes(t *testing.T, data []byte) (Info, error) {
	t.Helper()

	src := newCounting(data)
	info, err := Probe(t.Context(), src)
	assert.LessOrEqual(t, src.asked, maxRead, "the probe stays within its budget")

	return info, err
}

// TestProbeFixtures covers probing every generated audio fixture, with the samples the FLAC
// STREAMINFO blocks and the MP3 Info and Xing headers count. The fixtures are:
//   - FLAC at several rates, depths and channel counts.
//   - PCM, 24-bit extensible and float WAV.
//   - MPEG-1 and MPEG-2 MP3 after ID3v2 tags with cover art.
//   - Vorbis and Opus in Ogg.
//   - AAC in an M4A whose movie box follows its audio.
//   - 24-bit 96 kHz ALAC.
//   - a FLAC cut off after its header.
//   - a file that is not audio.
func TestProbeFixtures(t *testing.T) {
	t.Parallel()

	// tests maps each fixture to the format its header declares.
	tests := map[string]Info{
		"s16-44k-stereo.flac": {Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, Samples: 22_050},
		"s16-44k-mono.flac":   {Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, Samples: 22_050},
		"s24-96k-stereo.flac": {Codec: "FLAC", BitDepth: 24, SampleRate: 96_000, Samples: 48_000},
		"s16-48k-5ch1.flac":   {Codec: "FLAC", BitDepth: 16, SampleRate: 48_000, Samples: 24_000},
		"no-seektable.flac":   {Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, Samples: 22_050},
		"truncated.flac":      {Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, Samples: 22_050},
		"s16-44k.wav":         {Codec: "WAV", BitDepth: 16, SampleRate: 44_100},
		"s24-44k.wav":         {Codec: "WAV", BitDepth: 24, SampleRate: 44_100},
		"f32-44k.wav":         {Codec: "WAV", BitDepth: 32, SampleRate: 44_100},
		"vbr-art.mp3":         {Codec: "MP3", BitDepth: 0, SampleRate: 44_100, Samples: 21 * 1152},
		"cbr-22k-mono.mp3":    {Codec: "MP3", BitDepth: 0, SampleRate: 22_050, Samples: 22 * 576},
		"vorbis-44k.ogg":      {Codec: "VORBIS", BitDepth: 0, SampleRate: 44_100},
		"opus-44k.opus":       {Codec: "OPUS", BitDepth: 0, SampleRate: 48_000, InputRate: 48_000},
		"aac-44k.m4a":         {Codec: "AAC", BitDepth: 0, SampleRate: 44_100},
		"alac-s24-96k.m4a":    {Codec: "ALAC", BitDepth: 24, SampleRate: 96_000},
	}

	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			info, err := probeBytes(t, fixture(t, name))
			require.NoError(t, err)
			assert.Equal(t, want, info)
		})
	}

	t.Run("not audio", func(t *testing.T) {
		t.Parallel()

		_, err := probeBytes(t, fixture(t, "not-audio.mp3"))
		require.ErrorIs(t, err, ErrUnrecognized)
	})
}

// TestProbeFile covers probing an open file, the way the library scanner does. The probe reads
// through [os.File.ReadAt] and leaves the file's offset where it was.
func TestProbeFile(t *testing.T) {
	t.Parallel()

	file, err := os.Open(filepath.Join("..", "testdata", "s24-96k-stereo.flac"))
	require.NoError(t, err)

	defer file.Close()

	info, err := Probe(t.Context(), file)
	require.NoError(t, err)
	assert.Equal(t, Info{Codec: "FLAC", BitDepth: 24, SampleRate: 96_000, InputRate: 0, Samples: 48_000}, info)

	offset, err := file.Seek(0, io.SeekCurrent)
	require.NoError(t, err)
	assert.Zero(t, offset, "the probe does not move the file's offset")
}

// TestProbeFailures covers the failures that are not about the header: a context canceled
// before the probe and a read failure. Neither is [ErrUnrecognized], so a caller can tell a file
// it should try again from one it has read.
func TestProbeFailures(t *testing.T) {
	t.Parallel()

	t.Run("canceled", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := Probe(ctx, newCounting(fixture(t, "s16-44k.wav")))
		require.ErrorIs(t, err, context.Canceled)
		assert.NotErrorIs(t, err, ErrUnrecognized)
	})

	t.Run("read failure", func(t *testing.T) {
		t.Parallel()

		_, err := Probe(t.Context(), failingReader{err: errDisk})
		require.ErrorIs(t, err, errDisk)
		assert.NotErrorIs(t, err, ErrUnrecognized)
	})

	t.Run("short read without EOF", func(t *testing.T) {
		t.Parallel()

		_, err := Probe(t.Context(), failingReader{err: io.ErrUnexpectedEOF})
		require.ErrorIs(t, err, ErrUnrecognized, "a short read is the end of the file")
		assert.NotErrorIs(t, err, io.ErrUnexpectedEOF)
	})
}

// TestProbeFailsPartway covers a read failure at every step of probing each container. It
// surfaces as that failure rather than as [ErrUnrecognized]. So a file is never recorded as
// unrecognized because the disk failed while reading it.
func TestProbeFailsPartway(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"s16-44k-stereo.flac", "s24-44k.wav", "vbr-art.mp3", "vorbis-44k.ogg", "aac-44k.m4a", "alac-s24-96k.m4a",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := fixture(t, name)

			for reads := 0; ; reads++ {
				_, err := Probe(t.Context(), &failAfter{data: bytes.NewReader(data), reads: reads})
				if err == nil {
					break
				}

				require.ErrorIs(t, err, errDisk, "failing after %d reads", reads)
				assert.NotErrorIs(t, err, ErrUnrecognized, "failing after %d reads", reads)
			}
		})
	}
}

// TestProbeEmpty covers an empty file and files shorter than any signature, which are
// unrecognized rather than an end-of-file error.
func TestProbeEmpty(t *testing.T) {
	t.Parallel()

	for _, data := range [][]byte{nil, []byte("f"), []byte("fLaC"), []byte("ID3\x04\x00\x00")} {
		_, err := probeBytes(t, data)
		require.ErrorIs(t, err, ErrUnrecognized, "%q", data)
		assert.NotErrorIs(t, err, io.EOF, "%q", data)
	}
}

// TestSkipID3 covers finding the audio after an ID3v2 tag:
//   - a plain tag.
//   - a tag with a footer.
//   - bytes that look like a tag but hold a size that is not synchsafe.
//   - no tag.
func TestSkipID3(t *testing.T) {
	t.Parallel()

	// tests lists each start of a file and the offset of its audio.
	tests := []struct {
		// name names the case.
		name string
		// head is the start of the file.
		head string
		// want is the offset of the audio stream.
		want int64
	}{
		{name: "tag", head: "ID3\x04\x00\x00\x00\x00\x01\x01", want: 10 + 129},
		{name: "footer", head: "ID3\x04\x00\x10\x00\x00\x00\x05", want: 10 + 5 + 10},
		{name: "not synchsafe", head: "ID3\x04\x00\x00\x00\x00\x00\x80", want: 0},
		{name: "no tag", head: "fLaC\x00\x00\x00\x22\x00\x00", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			in := &source{src: newCounting([]byte(tt.head)), left: maxRead, boxes: maxBoxes}

			got, err := in.skipID3(0)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestReadLimits covers the reads a probe refuses: before the start of the file and past its
// budget. Both are [ErrUnrecognized], so a corrupt offset never becomes a read failure.
func TestReadLimits(t *testing.T) {
	t.Parallel()

	in := &source{src: newCounting(make([]byte, 64)), left: 16, boxes: maxBoxes}

	_, err := in.read(-1, 4)
	require.ErrorIs(t, err, ErrUnrecognized)

	_, err = in.read(0, 17)
	require.ErrorIs(t, err, ErrUnrecognized)

	buf, err := in.read(0, 16)
	require.NoError(t, err)
	assert.Len(t, buf, 16)

	_, err = in.read(16, 1)
	require.ErrorIs(t, err, ErrUnrecognized, "the budget is spent")
}

// TestPlausible covers rejecting formats no stream has: no codec, and sample rates, input rates
// and bit depths that are negative or too large.
func TestPlausible(t *testing.T) {
	t.Parallel()

	good := Info{Codec: "FLAC", BitDepth: 24, SampleRate: 192_000, InputRate: 0}
	assert.True(t, plausible(good))
	assert.True(t, plausible(Info{Codec: "ALAC", BitDepth: 0, SampleRate: 0, InputRate: 0}),
		"a codec alone is a format")

	// tests lists formats that are not plausible.
	tests := map[string]Info{
		"no codec":           {Codec: "", BitDepth: 16, SampleRate: 44_100},
		"negative rate":      {Codec: "WAV", BitDepth: 16, SampleRate: -1},
		"rate too high":      {Codec: "WAV", BitDepth: 16, SampleRate: maxSampleRate + 1},
		"negative depth":     {Codec: "WAV", BitDepth: -1, SampleRate: 44_100},
		"depth too high":     {Codec: "WAV", BitDepth: maxBitDepth + 1, SampleRate: 44_100},
		"input rate too big": {Codec: "OPUS", SampleRate: 48_000, InputRate: maxSampleRate + 1},
		"negative input":     {Codec: "OPUS", SampleRate: 48_000, InputRate: -1},
	}

	for name, info := range tests {
		assert.False(t, plausible(info), name)
	}
}

// TestProbeImplausible covers a header whose numbers are out of range, which is unrecognized
// rather than shown: a WAV file declaring a sample rate of 4 GHz.
func TestProbeImplausible(t *testing.T) {
	t.Parallel()

	_, err := probeBytes(t, wavFile(chunk(fmtChunk, fmtBody(formatPCM, 0xffffffff, 16))))
	require.ErrorIs(t, err, ErrUnrecognized)
}
