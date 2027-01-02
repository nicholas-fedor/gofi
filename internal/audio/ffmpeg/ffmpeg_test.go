// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"bytes"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// testFFmpegRate is the rate the tests decode at.
const testFFmpegRate = 44100

// ffmpegOrSkip returns the decoder, skipping the test where ffmpeg is not installed.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Decoder: the decoder.
func ffmpegOrSkip(t *testing.T) *Decoder {
	t.Helper()

	ff, err := Find(t.Context(), testFFmpegRate)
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
func makeAudio(t *testing.T, ff *Decoder, name string) string {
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
func drainPeak(dec *decode.Decoded) (int, float64) {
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

// TestFFmpegRootFile covers a file opened inside a root decoding from its path. ffmpeg reads it in
// its place, and its length is known.
func TestFFmpegRootFile(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)
	path := makeAudio(t, ff, "tone.m4a")

	root, err := os.OpenRoot(filepath.Dir(path))
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })

	file, err := root.Open(filepath.Base(path))
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), decode.Input{Body: file, Path: path, Codec: audio.CodecUnknown, Rate: 0})
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	assert.True(t, dec.Seekable)
	assert.InDelta(t, testFFmpegRate, dec.Frames, testFFmpegRate/10)
}

// TestFFmpegFile covers an M4A file decoding to about one second of tone with its length known.
// It also covers seeking halfway and the stream refusing use after Close.
func TestFFmpegFile(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)
	path := makeAudio(t, ff, "tone.m4a")

	length, err := ff.Length(t.Context(), path)
	require.NoError(t, err)
	assert.InDelta(t, time.Second.Seconds(), length.Seconds(), 0.1)

	file, err := os.Open(path)
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), decode.Input{Body: file, Path: file.Name(), Codec: audio.CodecUnknown, Rate: 0})
	require.NoError(t, err)
	assert.True(t, dec.Seekable)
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

// TestFFmpegPipe covers a stream fed through stdin, such as AAC radio, which plays with no length
// and cannot seek.
func TestFFmpegPipe(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)

	raw, err := os.ReadFile(makeAudio(t, ff, "tone.aac"))
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), decode.Input{Body: io.NopCloser(bytes.NewReader(raw)), Path: "", Codec: audio.CodecUnknown, Rate: 0})
	require.NoError(t, err)
	assert.False(t, dec.Seekable)
	assert.Zero(t, dec.Frames)

	frames, peak := drainPeak(dec)
	assert.InDelta(t, testFFmpegRate, frames, testFFmpegRate/5)
	assert.Greater(t, peak, 0.05)
	require.ErrorIs(t, dec.Stream.Seek(10), audio.ErrNotSeekable)
	require.NoError(t, dec.Stream.Close())
}

// TestFFmpegOpensNothingElse covers a file and a stream whose content is an HLS playlist in
// place of audio. ffmpeg fetches none of the addresses in the playlist.
func TestFFmpegOpensNothingElse(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)

	var fetched atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetched.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	playlist := []byte("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\n" + server.URL + "/a.ts\n#EXT-X-ENDLIST\n")
	path := filepath.Join(t.TempDir(), "disguised.m4a")
	require.NoError(t, os.WriteFile(path, playlist, 0o600))

	_, _ = ff.Length(t.Context(), path)

	file, err := os.Open(path)
	require.NoError(t, err)

	// inputs are the playlist read by its path and fed through stdin.
	inputs := []struct {
		// src is the input.
		src io.ReadCloser
		// path is its path, or "" for stdin.
		path string
	}{{src: file, path: path}, {src: io.NopCloser(bytes.NewReader(playlist)), path: ""}}

	for _, in := range inputs {
		dec, err := ff.Decode(t.Context(), decode.Input{Body: in.src, Path: in.path, Codec: audio.CodecUnknown, Rate: 0})
		require.NoError(t, err)

		frames, _ := drainPeak(dec)
		assert.Zero(t, frames)
		require.NoError(t, dec.Stream.Close())
	}

	assert.Zero(t, fetched.Load(), "ffmpeg fetched an address the playlist named")
}

// TestFFmpegFailures covers a file that is not audio, whose decode ends with ffmpeg's error, and a
// length that cannot be read.
func TestFFmpegFailures(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)
	junk := filepath.Join(t.TempDir(), "junk.m4a")
	require.NoError(t, os.WriteFile(junk, []byte("not audio at all"), 0o600))

	_, err := ff.Length(t.Context(), junk)
	require.ErrorIs(t, err, decode.ErrUnsupportedCodec)

	file, err := os.Open(junk)
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), decode.Input{Body: file, Path: file.Name(), Codec: audio.CodecUnknown, Rate: 0})
	require.NoError(t, err)
	assert.False(t, dec.Seekable, "no length, no seeking")

	frames, _ := drainPeak(dec)
	assert.Zero(t, frames)
	require.Error(t, dec.Stream.Err())
	require.NoError(t, dec.Stream.Close())
}

// failingInput is an input that fails at once.
type failingInput struct {
	// err is the failure every read returns.
	err error
}

// Read fails.
//
// Returns:
//   - int: always 0.
//   - error: the input's failure.
func (f failingInput) Read([]byte) (int, error) { return 0, f.err }

// Close does nothing.
//
// Returns:
//   - error: always nil.
func (failingInput) Close() error { return nil }

// TestFFmpegInputFailure covers a stream whose input fails before ffmpeg read any audio. The decode
// ends with the input's failure, not with ffmpeg's complaint about the missing input.
func TestFFmpegInputFailure(t *testing.T) {
	t.Parallel()

	ff := ffmpegOrSkip(t)
	failed := errors.New("yt-dlp: Failed to resolve the media host")

	dec, err := ff.Decode(t.Context(), decode.Input{
		Body: failingInput{err: failed}, Path: "", Codec: audio.CodecUnknown, Rate: 0,
	})
	require.NoError(t, err)

	frames, _ := drainPeak(dec)
	assert.Zero(t, frames)
	require.ErrorIs(t, dec.Stream.Err(), failed)
	assert.NotContains(t, dec.Stream.Err().Error(), "exit status")
	require.NoError(t, dec.Stream.Close())
}

// TestFindFFmpegMissing covers ffmpeg missing from the PATH. It sets the environment, so it does
// not run in parallel.
func TestFindFFmpegMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := Find(t.Context(), testFFmpegRate)
	require.ErrorIs(t, err, errNotInstalled)
	assert.False(t, Installed())
}

// TestFindFFmpegSoxr covers telling whether ffmpeg has the SoX resampler from whether a conversion
// through it runs, with stand-ins for ffmpeg that succeed and fail. It sets the environment, so it
// does not run in parallel.
func TestFindFFmpegSoxr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}

	for _, tc := range []struct {
		name string
		exit string
		want bool
	}{
		{name: "with soxr", exit: "0", want: true},
		{name: "without soxr", exit: "1", want: false},
	} {
		dir := t.TempDir()
		script := "#!/bin/sh\nexit " + tc.exit + "\n"

		require.NoError(t, os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte(script), 0o700))
		t.Setenv("PATH", dir)

		ff, err := Find(t.Context(), testFFmpegRate)
		require.NoError(t, err, tc.name)
		assert.Equal(t, tc.want, ff.Soxr(), tc.name)
		assert.True(t, Installed(), tc.name)
	}
}

// TestFFmpegResamples covers a 44.1 kHz file decoding at 96 kHz, through the SoX resampler where
// ffmpeg has it and through ffmpeg's own resampler otherwise.
func TestFFmpegResamples(t *testing.T) {
	t.Parallel()

	found := ffmpegOrSkip(t)
	path := makeAudio(t, found, "tone.m4a")

	for _, soxr := range []bool{true, false} {
		if soxr && !found.Soxr() {
			continue
		}

		ff := &Decoder{path: found.path, rate: 96_000, soxr: soxr}

		file, err := os.Open(path)
		require.NoError(t, err)

		dec, err := ff.Decode(t.Context(), decode.Input{Body: file, Path: file.Name(), Codec: audio.CodecUnknown, Rate: 0})
		require.NoError(t, err)

		frames, peak := drainPeak(dec)
		assert.InDelta(t, 96_000, frames, 96_000/10, "soxr %t", soxr)
		assert.Greater(t, peak, 0.05, "soxr %t", soxr)
		require.NoError(t, dec.Stream.Close())
	}
}

// TestFFmpegOwnRate covers decoding at each file's own rate. An ALAC file at 96 kHz decodes at 96
// kHz with its length known. A stream on stdin decodes at the default rate, because ffmpeg cannot
// read its rate ahead.
func TestFFmpegOwnRate(t *testing.T) {
	t.Parallel()

	found := ffmpegOrSkip(t)
	ff := &Decoder{path: found.path, rate: 0, soxr: found.soxr}
	path := filepath.Join(t.TempDir(), "tone.m4a")

	cmd := exec.CommandContext(t.Context(), ff.path, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1:sample_rate=96000", "-c:a", "alac", path)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	length, rate, err := ff.probe(t.Context(), path)
	require.NoError(t, err)
	assert.Equal(t, 96_000, rate)
	assert.InDelta(t, time.Second.Seconds(), length.Seconds(), 0.1)

	file, err := os.Open(path)
	require.NoError(t, err)

	dec, err := ff.Decode(t.Context(), decode.Input{Body: file, Path: file.Name(), Codec: audio.CodecUnknown, Rate: 0})
	require.NoError(t, err)
	assert.Equal(t, 96_000, int(dec.Format.SampleRate))
	assert.InDelta(t, 96_000, dec.Frames, 96_000/10)

	frames, _ := drainPeak(dec)
	assert.InDelta(t, 96_000, frames, 96_000/10)
	require.NoError(t, dec.Stream.Close())

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	piped, err := ff.Decode(t.Context(), decode.Input{Body: io.NopCloser(bytes.NewReader(raw)), Path: "", Codec: audio.CodecUnknown, Rate: 0})
	require.NoError(t, err)
	assert.Equal(t, output.DefaultSampleRate, int(piped.Format.SampleRate))
	require.NoError(t, piped.Stream.Close())
}

// TestFFmpegStreamAtItsRate covers a stream on stdin that only ffmpeg decodes, such as an AIFF file
// a server sends, for a decoder of each file's own rate.
//
// It decodes at the rate the caller knows, such as its item's. Without one, it decodes at the
// default rate.
func TestFFmpegStreamAtItsRate(t *testing.T) {
	t.Parallel()

	found := ffmpegOrSkip(t)
	ff := &Decoder{path: found.path, rate: 0, soxr: found.soxr}
	path := filepath.Join(t.TempDir(), "tone.aiff")

	cmd := exec.CommandContext(t.Context(), ff.path, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=0.5:sample_rate=96000", path)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	for hint, want := range map[int]int{96_000: 96_000, 0: output.DefaultSampleRate} {
		dec, err := ff.Decode(t.Context(), decode.Input{Body: io.NopCloser(bytes.NewReader(raw)), Path: "", Codec: audio.CodecUnknown, Rate: hint})
		require.NoError(t, err)
		assert.Equal(t, want, int(dec.Format.SampleRate), "hint %d", hint)

		frames, _ := drainPeak(dec)
		assert.InDelta(t, want/2, frames, float64(want)/10, "half a second at %d Hz", want)
		require.NoError(t, dec.Stream.Close())
	}
}

// TestFFmpegEnv covers the environment ffmpeg runs with. It keeps where ffmpeg finds its libraries
// and the folders Windows programs read, in any case. Variables such as FFREPORT are left out with
// the rest of the user's environment, since it would make ffmpeg write a report.
func TestFFmpegEnv(t *testing.T) {
	t.Parallel()

	env := []string{
		"PATH=/usr/bin", "LD_LIBRARY_PATH=/opt/lib", "FFREPORT=file=/tmp/x.log", "HOME=/home/user",
		"SystemRoot=C:\\Windows", "AV_LOG_FORCE_COLOR=1", "LASTFM_TOKEN=secret",
	}

	assert.Equal(t, []string{"PATH=/usr/bin", "LD_LIBRARY_PATH=/opt/lib", "SystemRoot=C:\\Windows"}, ffmpegEnv(env))
}

// TestClockLength covers a duration line's parts, and parts that do not parse. A file's header can
// claim any length, and one past the longest Duration, about 292 years, is that Duration rather
// than a wrapped number.
func TestClockLength(t *testing.T) {
	t.Parallel()

	length, err := clockLength([]byte("1"), []byte("02"), []byte("03.5"))
	require.NoError(t, err)
	assert.Equal(t, time.Hour+2*time.Minute+3500*time.Millisecond, length)

	length, err = clockLength([]byte("9999999999"), []byte("00"), []byte("00"))
	require.NoError(t, err)
	assert.Equal(t, time.Duration(math.MaxInt64), length)

	_, err = clockLength([]byte("x"), []byte("02"), []byte("03"))
	require.Error(t, err)
}

// TestFFmpegCodecs covers the formats that go to ffmpeg, and Decode refusing them.
func TestFFmpegCodecs(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a.m4a", "b.OPUS", "c.aac", "d.webm", "e.wma"} {
		assert.False(t, decode.Native(audio.CodecForName(name)), name)
	}

	_, err := decode.Decode(t.Context(), io.NopCloser(bytes.NewReader(nil)), audio.CodecM4A)
	require.ErrorIs(t, err, decode.ErrNeedsFFmpeg)
}

// TestDemuxers covers the demuxers of the codecs gofi may hand ffmpeg.
//
// Each codec with a label must have one that reads it, so a new codec without one fails here rather
// than in playback. It also covers the list of demuxers ffmpeg may use, which has those of every codec
// once each, in order.
func TestDemuxers(t *testing.T) {
	t.Parallel()

	for codec := audio.CodecUnknown + 1; codec.String() != ""; codec++ {
		assert.NotEmpty(t, demuxers[codec], "codec %s has no demuxer", codec)
	}

	names := strings.Split(formatWhitelist, ",")
	assert.True(t, slices.IsSorted(names), "the whitelist is in order")
	assert.Len(t, slices.Compact(slices.Clone(names)), len(names), "each demuxer is named once")

	for _, names := range demuxers {
		for _, name := range names {
			assert.Contains(t, strings.Split(formatWhitelist, ","), name)
		}
	}
}
