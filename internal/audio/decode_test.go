// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"bytes"
	"context"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// trackingCloser is a seekable source that records whether it was closed.
type trackingCloser struct {
	*bytes.Reader

	closed int
}

// Close counts the call and always succeeds.
func (t *trackingCloser) Close() error {
	t.closed++

	return nil
}

// streamOnly hides io.Seeker, like a network response body.
type streamOnly struct {
	io.Reader
}

// Close always succeeds.
func (streamOnly) Close() error { return nil }

// fixture reads the named file from testdata, failing the test when it cannot.
func fixture(tb testing.TB, name string) []byte {
	tb.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(tb, err)

	return data
}

// drain streams dec to the end and returns the frame count and peak amplitude.
func drain(t *testing.T, dec *Decoded) (int, float64) {
	t.Helper()

	buf := make([][2]float64, 1024)
	total, peak := 0, 0.0

	for {
		n, ok := dec.Stream.Stream(buf)
		for _, frame := range buf[:n] {
			peak = max(peak, math.Abs(frame[0]), math.Abs(frame[1]))
		}

		total += n

		if !ok {
			break
		}
	}

	require.NoError(t, dec.Stream.Err())

	return total, peak
}

// TestDecodeFixtures covers decoding every supported codec and layout from testdata: the
// reported format, length, warnings and seekability, that the decoded audio is not silent, and
// that closing the stream closes the source.
func TestDecodeFixtures(t *testing.T) {
	t.Parallel()

	// tests lists each fixture with the codec, format and length Decode reports for it.
	// Tolerance allows for codecs that pad or trim frames.
	tests := []struct {
		file      string
		codec     Codec
		warnings  []Warning
		rate      int
		frames    int
		tolerance int
		precision int
	}{
		{file: "s16-44k-stereo.flac", codec: CodecFLAC, rate: 44100, frames: 22050, precision: 2},
		{file: "s16-44k-mono.flac", codec: CodecFLAC, rate: 44100, frames: 22050, precision: 2},
		{file: "s24-96k-stereo.flac", codec: CodecFLAC, rate: 96000, frames: 48000, precision: 3},
		{
			file:      "s16-48k-5ch1.flac",
			codec:     CodecFLAC,
			rate:      48000,
			frames:    24000,
			precision: 2,
			warnings:  []Warning{WarnFrontChannelsOnly},
		},
		{file: "no-seektable.flac", codec: CodecFLAC, rate: 44100, frames: 22050, precision: 2},
		{
			file:   "vbr-art.mp3",
			codec:  CodecMP3,
			rate:   44100,
			frames: 22050,
			// go-mp3 keeps the encoder delay and padding, so MP3 is not gapless.
			tolerance: 4 * 1152,
			precision: 2,
		},
		{
			file:      "vorbis-44k.ogg",
			codec:     CodecVorbis,
			rate:      44100,
			frames:    22050,
			tolerance: 1,
			precision: 2,
		},
		{file: "s16-44k.wav", codec: CodecWAV, rate: 44100, frames: 22050, precision: 2},
		{file: "s24-44k.wav", codec: CodecWAV, rate: 44100, frames: 22050, precision: 3},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.codec, CodecForName(tt.file))

			src := &trackingCloser{Reader: bytes.NewReader(fixture(t, tt.file))}

			dec, err := Decode(t.Context(), src, tt.codec)
			require.NoError(t, err)

			assert.Equal(t, tt.rate, int(dec.Format.SampleRate))
			assert.Equal(t, tt.precision, dec.Format.Precision)
			assert.InDelta(t, tt.frames, dec.Frames, float64(tt.tolerance))
			assert.True(t, dec.Seekable)
			assert.Equal(t, tt.warnings, dec.Warnings)

			total, peak := drain(t, dec)
			assert.InDelta(t, dec.Frames, total, float64(tt.tolerance), "streamed frames")
			assert.Greater(t, peak, 0.01, "decoded audio is not silent")

			require.NoError(t, dec.Stream.Close())
			assert.Equal(t, 1, src.closed, "closing the stream closes the source")
		})
	}
}

// TestDecodeSeek covers seeking each seekable fixture to its midpoint and streaming the rest.
func TestDecodeSeek(t *testing.T) {
	t.Parallel()

	// files lists one fixture per codec, plus a FLAC file without a seek table.
	files := []string{
		"s16-44k-stereo.flac",
		"no-seektable.flac",
		"vbr-art.mp3",
		"vorbis-44k.ogg",
		"s16-44k.wav",
	}

	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			t.Parallel()

			src := &trackingCloser{Reader: bytes.NewReader(fixture(t, file))}

			dec, err := Decode(t.Context(), src, CodecForName(file))
			require.NoError(t, err)

			defer dec.Stream.Close()

			target := dec.Frames / 2
			require.NoError(t, dec.Stream.Seek(target))
			assert.Equal(t, target, dec.Stream.Position())

			rest, _ := drain(t, dec)
			assert.InDelta(t, dec.Frames-target, rest, 1)
		})
	}
}

// TestDecodeNonSeekableSource covers that a source without io.Seeker decodes as not seekable.
func TestDecodeNonSeekableSource(t *testing.T) {
	t.Parallel()

	src := streamOnly{Reader: bytes.NewReader(fixture(t, "s16-44k-stereo.flac"))}

	dec, err := Decode(t.Context(), src, CodecFLAC)
	require.NoError(t, err)

	defer dec.Stream.Close()

	assert.False(t, dec.Seekable)
}

// TestDecodeErrors covers the inputs Decode rejects and that it closes the source on every
// failure.
func TestDecodeErrors(t *testing.T) {
	t.Parallel()

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	// tests lists the inputs Decode rejects and, where it is matchable, the error each wraps.
	tests := []struct {
		ctx     context.Context //nolint:containedctx // Test input.
		wantErr error
		name    string
		file    string
		codec   Codec
	}{
		{name: "float wav", file: "f32-44k.wav", codec: CodecWAV},
		{name: "truncated flac", file: "truncated.flac", codec: CodecFLAC},
		{name: "not audio", file: "not-audio.mp3", codec: CodecMP3},
		{name: "wrong codec", file: "s16-44k.wav", codec: CodecVorbis},
		{
			name:    "unknown codec",
			file:    "s16-44k.wav",
			codec:   CodecUnknown,
			wantErr: ErrUnsupportedCodec,
		},
		{
			name:    "canceled context",
			file:    "s16-44k.wav",
			codec:   CodecWAV,
			ctx:     canceled,
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.ctx
			if ctx == nil {
				ctx = t.Context()
			}

			src := &trackingCloser{Reader: bytes.NewReader(fixture(t, tt.file))}

			dec, err := Decode(ctx, src, tt.codec)
			require.Error(t, err)
			assert.Nil(t, dec)
			assert.Positive(t, src.closed, "the source is closed on error")

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

// TestCodecForName covers mapping file names to codecs by their extension, ignoring case and
// directory names.
func TestCodecForName(t *testing.T) {
	t.Parallel()

	// tests maps each file name to the codec CodecForName picks for it.
	tests := map[string]Codec{
		"a.mp3":            CodecMP3,
		"/x/y/B.FLAC":      CodecFLAC,
		"c.ogg":            CodecVorbis,
		"d.oga":            CodecVorbis,
		"e.wav":            CodecWAV,
		"f.m4a":            CodecFFmpeg,
		"no-extension":     CodecUnknown,
		"dir.flac/song.xx": CodecUnknown,
	}

	for name, want := range tests {
		assert.Equal(t, want, CodecForName(name), name)
	}
}

// TestCodecAndWarningStrings covers the String methods of Codec and Warning, including values
// out of range.
func TestCodecAndWarningStrings(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "flac", CodecFLAC.String())
	assert.Equal(t, "unknown", CodecUnknown.String())
	assert.Equal(t, "codec(99)", Codec(99).String())
	assert.Equal(t, "length unknown, seeking disabled", WarnUnknownLength.String())
	assert.Equal(t, "warning(99)", Warning(99).String())
}
