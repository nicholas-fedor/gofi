// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"bytes"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testFFmpegRate is the rate the tests decode at.
const testFFmpegRate = 44100

// ffmpegOrSkip returns the decoder, skipping the test where ffmpeg is not installed.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *FFmpeg: the decoder.
func ffmpegOrSkip(t *testing.T) *FFmpeg {
	t.Helper()

	ff, err := FindFFmpeg(testFFmpegRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	return ff
}

// makeAudio has ffmpeg write a one-second tone in the format the name's extension gives.
//
// Parameters:
//   - t: the test.
//   - ff: the decoder, whose ffmpeg writes the file.
//   - name: the file name, such as tone.m4a.
//
// Returns:
//   - string: the file path.
func makeAudio(t *testing.T, ff *FFmpeg, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	cmd := exec.CommandContext(t.Context(), ff.path, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:a", "aac", path)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	return path
}

// drainPeak reads a stream to its end and returns how many frames it gave and the loudest
// sample.
//
// Parameters:
//   - dec: the decoded stream.
//
// Returns:
//   - int: the frame count.
//   - float64: the largest absolute sample.
func drainPeak(dec *Decoded) (int, float64) {
	buf := make([][2]float64, 1024)
	total, peak := 0, 0.0

	for {
		n, ok := dec.Stream.Stream(buf)
		for _, frame := range buf[:n] {
			peak = max(peak, math.Abs(frame[0]), math.Abs(frame[1]))
		}

		total += n

		if !ok {
			return total, peak
		}
	}
}

// TestFFmpegFile covers an M4A file decoding to about one second of tone with its length known,
// seeking halfway, and the stream refusing use after Close.
func TestFFmpegFile(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)
	path := makeAudio(t, ff, "tone.m4a")

	length, err := ff.Length(t.Context(), path)
	require.NoError(t, err)
	assert.InDelta(t, time.Second.Seconds(), length.Seconds(), 0.1)

	file, err := os.Open(path)
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), file)
	require.NoError(t, err)
	assert.True(t, dec.Seekable)
	assert.Equal(t, CodecFFmpeg, dec.Codec)
	assert.InDelta(t, testFFmpegRate, dec.Frames, testFFmpegRate/10)

	frames, peak := drainPeak(dec)
	assert.InDelta(t, testFFmpegRate, frames, testFFmpegRate/10)
	assert.Greater(t, peak, 0.05, "the tone is audible")
	assert.LessOrEqual(t, peak, 1.0)
	require.NoError(t, dec.Stream.Err())

	require.NoError(t, dec.Stream.Seek(testFFmpegRate/2))
	assert.Equal(t, testFFmpegRate/2, dec.Stream.Position())

	rest, _ := drainPeak(dec)
	assert.InDelta(t, testFFmpegRate/2, rest, testFFmpegRate/10)

	require.NoError(t, dec.Stream.Close())

	n, ok := dec.Stream.Stream(make([][2]float64, 8))
	assert.Zero(t, n)
	assert.False(t, ok)
	require.ErrorIs(t, dec.Stream.Err(), errFFmpegClosed)
}

// TestFFmpegPipe covers a stream fed through stdin, such as AAC radio: it plays with no length
// and cannot seek.
func TestFFmpegPipe(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)

	raw, err := os.ReadFile(makeAudio(t, ff, "tone.aac"))
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), io.NopCloser(bytes.NewReader(raw)))
	require.NoError(t, err)
	assert.False(t, dec.Seekable)
	assert.Zero(t, dec.Frames)

	frames, peak := drainPeak(dec)
	assert.InDelta(t, testFFmpegRate, frames, testFFmpegRate/5)
	assert.Greater(t, peak, 0.05)
	require.ErrorIs(t, dec.Stream.Seek(10), ErrNotSeekable)
	require.NoError(t, dec.Stream.Close())
}

// TestFFmpegFailures covers a file that is not audio, whose decode ends with ffmpeg's error, and
// a length that cannot be read.
func TestFFmpegFailures(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)
	junk := filepath.Join(t.TempDir(), "junk.m4a")
	require.NoError(t, os.WriteFile(junk, []byte("not audio at all"), 0o600))

	_, err := ff.Length(t.Context(), junk)
	require.ErrorIs(t, err, ErrUnsupportedCodec)

	file, err := os.Open(junk)
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), file)
	require.NoError(t, err)
	assert.False(t, dec.Seekable, "no length, no seeking")

	frames, _ := drainPeak(dec)
	assert.Zero(t, frames)
	require.Error(t, dec.Stream.Err())
	require.NoError(t, dec.Stream.Close())
}

// TestFindFFmpegMissing covers ffmpeg missing from the PATH. It sets the environment, so it does
// not run in parallel.
func TestFindFFmpegMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := FindFFmpeg(testFFmpegRate)
	require.ErrorIs(t, err, ErrNoFFmpeg)
}

// TestClockLength covers parts of a duration line that do not parse.
func TestClockLength(t *testing.T) {
	t.Parallel()

	length, err := clockLength([]byte("1"), []byte("02"), []byte("03.5"))
	require.NoError(t, err)
	assert.Equal(t, time.Hour+2*time.Minute+3500*time.Millisecond, length)

	_, err = clockLength([]byte("x"), []byte("02"), []byte("03"))
	require.Error(t, err)
}

// TestLimitedWriter covers keeping only the first bytes while reporting every write as whole.
func TestLimitedWriter(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	w := &limitedWriter{w: &buf, mu: sync.Mutex{}, left: 4}

	n, err := w.Write([]byte("abcdef"))
	require.NoError(t, err)
	assert.Equal(t, 6, n)

	_, err = w.Write([]byte("gh"))
	require.NoError(t, err)
	assert.Equal(t, "abcd", buf.String())
}

// TestCodecForFFmpegNames covers the extensions that go to ffmpeg, and Decode refusing them.
func TestCodecForFFmpegNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a.m4a", "b.OPUS", "c.aac", "d.webm", "e.wma"} {
		assert.Equal(t, CodecFFmpeg, CodecForName(name), name)
	}

	assert.Equal(t, "ffmpeg", CodecFFmpeg.String())

	_, err := Decode(t.Context(), io.NopCloser(bytes.NewReader(nil)), CodecFFmpeg)
	require.ErrorIs(t, err, ErrNeedsFFmpeg)
}
