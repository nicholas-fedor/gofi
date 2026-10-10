// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// errFull is what a listener that took all it wanted says.
var errFull = errors.New("the listener took all it wanted")

// cappedWriter takes at most limit bytes, then fails every write.
type cappedWriter struct {
	// buf holds what it took.
	buf bytes.Buffer
	// limit is how many bytes it takes.
	limit int
}

// Write takes p while the limit allows, and fails once it is reached.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: the bytes taken.
//   - error: errFull once the limit is reached.
func (w *cappedWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.limit {
		return 0, errFull
	}

	return w.buf.Write(p)
}

// TestSilentFrames covers the station's frames decoding through gofi's own MP3 decoder to
// silence at 44.1 kHz.
func TestSilentFrames(t *testing.T) {
	t.Parallel()

	frames := bytes.Repeat(silentFrame(), 40)

	decoded, err := audio.Decode(t.Context(), io.NopCloser(bytes.NewReader(frames)), audio.CodecMP3)
	require.NoError(t, err)

	t.Cleanup(func() { _ = decoded.Stream.Close() })

	assert.Equal(t, 44100, int(decoded.Format.SampleRate))

	samples := make([][2]float64, 4096)
	n, ok := decoded.Stream.Stream(samples)
	require.True(t, ok)
	require.Positive(t, n)

	for _, sample := range samples[:n] {
		assert.Zero(t, sample, "the frames are silent")
	}
}

// TestPlayMetadata covers the ICY framing: the title's block after the first interval of audio,
// an empty block after each later one, and no blocks without an interval.
func TestPlayMetadata(t *testing.T) {
	t.Parallel()

	const metaint = 1000

	meta := icyMetadata("Bonobo - Kerala")
	require.Equal(t, byte(2), meta[0], "the title takes two 16-byte units")
	assert.Equal(t, "StreamTitle='Bonobo - Kerala';", string(bytes.TrimRight(meta[1:], "\x00")))

	out := &cappedWriter{buf: bytes.Buffer{}, limit: 2*metaint + len(meta) + 1}
	play(t.Context(), out, metaint, "Bonobo - Kerala")

	got := out.buf.Bytes()
	require.Len(t, got, 2*metaint+len(meta)+1)
	assert.Equal(t, silentFrame()[:4], got[:4], "the audio starts on a frame")
	assert.Equal(t, meta, got[metaint:metaint+len(meta)])
	assert.Equal(t, byte(0), got[len(got)-1], "a later block is empty")

	plain := &cappedWriter{buf: bytes.Buffer{}, limit: 3 * frameSize}
	play(t.Context(), plain, 0, "Bonobo - Kerala")
	assert.Equal(t, bytes.Repeat(silentFrame(), 3), plain.buf.Bytes())
}

// TestStationThroughRadioSource covers the fake station through gofi's own radio source: the
// stream opens as MP3, its ICY headers report the station's details, its metadata reports the
// title on air, and the audio decodes to silence once the metadata is stripped.
func TestStationThroughRadioSource(t *testing.T) {
	t.Parallel()

	station := NewStation()
	t.Cleanup(station.Close)

	titles, streams := radio.NewTitles(), radio.NewStreams()
	source := radio.NewSource(httpx.NewClient(), titles)
	source.UseStreams(streams)

	opened, err := source.Open(t.Context(), station.URL())
	require.NoError(t, err)

	t.Cleanup(func() { _ = opened.Body.Close() })

	assert.Equal(t, "station.mp3", opened.Name)

	ref, stream, ok := streams.Next(t.Context())
	require.True(t, ok)
	assert.Equal(t, station.URL(), ref)
	assert.Equal(t, playback.Stream{
		Name: "Groove Salad", Genre: "Ambient", Description: "Ambient beats & grooves",
		Format:   playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
		Variable: false, ICY: true,
	}, stream)

	decoded, err := audio.Decode(t.Context(), opened.Body, audio.CodecMP3)
	require.NoError(t, err)

	samples := make([][2]float64, 2*stationMetaint)
	n, ok := decoded.Stream.Stream(samples)
	require.True(t, ok)

	for _, sample := range samples[:n] {
		require.Zero(t, sample, "the stripped audio is silent")
	}

	_, title, ok := titles.Next(t.Context())
	require.True(t, ok)
	assert.Equal(t, "Bonobo - Kerala", title)
}
