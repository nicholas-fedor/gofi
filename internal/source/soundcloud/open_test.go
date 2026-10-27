// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/stream/hls"
)

// trackLength is how long the fake's audio lasts, a frame's worth either side.
const trackLength = 4 * time.Second

// registered returns a registry with the source registered under its key, and the item of a
// track of the fake's catalog.
//
// Parameters:
//   - src: the source.
//   - id: the track's ID.
//
// Returns:
//   - *sources.Registry: the registry.
//   - *playback.Item: the item.
func registered(src *Source, id int) (*source.Registry, *playback.Item) {
	reg := source.NewRegistry()
	reg.Register(src.key, source.Player{Open: src, Seek: src})

	return reg, &playback.Item{Source: src.key, Ref: soundcloudtest.TrackURN(id)}
}

// played decodes a stream to its end.
//
// Parameters:
//   - t: the test.
//   - dec: the decoder.
//
// Returns:
//   - [time.Duration]: how long it played.
func played(t *testing.T, dec *decode.Decoded) time.Duration {
	t.Helper()

	defer func() { _ = dec.Stream.Close() }()

	frames := 0
	buf := make([][2]float64, 4096)

	for {
		read, ok := dec.Stream.Stream(buf)
		frames += read

		if !ok || read == 0 {
			break
		}
	}

	require.NoError(t, dec.Stream.Err())

	return dec.Format.SampleRate.D(frames)
}

// TestOpenHLS covers a track that plays through MP3 over HLS, which gofi decodes itself: the
// stream link resolves with the token on the API's host, the CDN serves the segments without
// it, and the whole track plays. MP3 comes before the AAC the track also has.
func TestOpenHLS(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)
	reg, item := registered(src, soundcloudtest.NightDrive)

	dec, err := open.New(reg, nil, nil).Open(t.Context(), item)
	require.NoError(t, err)
	assert.InDelta(t, trackLength.Seconds(), played(t, dec).Seconds(), 0.1)

	assert.Contains(t, fake.CDNCalls(), "GET /media/mp3/mp3-0.mp3")
	assert.Contains(t, fake.CDNCalls(), "GET /media/mp3/mp3-1.mp3")
	assert.Zero(t, fake.Leaks(), "the CDN never sees the token")
}

// TestOpenAtHLS covers a seek in an HLS track: the stream starts at the segment that holds the
// new position, which it reports, and the registry decodes from there to the position exactly.
func TestOpenAtHLS(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)
	ref := soundcloudtest.TrackURN(soundcloudtest.NightDrive)

	stream, err := src.OpenAt(t.Context(), ref, 2500*time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, 2011429*time.Microsecond, stream.Start, "the second segment's start")
	assert.InDelta(t, trackLength.Seconds(), stream.Length.Seconds(), 0.1)
	require.NoError(t, stream.Body.Close())
	assert.NotContains(t, fake.CDNCalls(), "GET /media/mp3/mp3-0.mp3", "the first segment is not fetched")

	reg, item := registered(src, soundcloudtest.NightDrive)

	dec, start, err := open.New(reg, nil, nil).OpenAt(t.Context(), item, 2500*time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, 2500*time.Millisecond, start)
	assert.InDelta(t, 1.5, played(t, dec).Seconds(), 0.1)
}

// TestOpenProgressive covers a track with a progressive MP3, which comes first: it plays whole,
// and a seek asks the CDN for the byte the position falls on at 128 kbit/s.
func TestOpenProgressive(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)
	reg, item := registered(src, soundcloudtest.MorningLight)

	dec, err := open.New(reg, nil, nil).Open(t.Context(), item)
	require.NoError(t, err)
	assert.InDelta(t, trackLength.Seconds(), played(t, dec).Seconds(), 0.1)

	stream, err := src.OpenAt(t.Context(), item.Ref, 2*time.Second)
	require.NoError(t, err)
	assert.Equal(t, 2*time.Second, stream.Start)
	assert.Equal(t, media.CodecMP3, stream.Codec)
	require.NoError(t, stream.Body.Close())

	assert.Equal(t, []string{"", "bytes=32000-"}, fake.Ranges())

	dec, start, err := open.New(reg, nil, nil).OpenAt(t.Context(), item, 3*time.Second)
	require.NoError(t, err)
	assert.Equal(t, 3*time.Second, start)
	assert.InDelta(t, 1, played(t, dec).Seconds(), 0.15)
	assert.Zero(t, fake.Leaks())
}

// TestOpenAAC covers tracks that have AAC over HLS alone, at 160 or 96 kbit/s: the stream sends
// the fragmented MP4's initialization section, then its segments, named .m4a for ffmpeg, which
// decodes the whole track when it is installed.
func TestOpenAAC(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	init, err := os.ReadFile("soundcloudtest/testdata/init.mp4")
	require.NoError(t, err)

	for _, id := range []int{soundcloudtest.OnlyAAC, soundcloudtest.LowAAC} {
		stream, openErr := src.Open(t.Context(), soundcloudtest.TrackURN(id))
		require.NoError(t, openErr)
		assert.Equal(t, media.CodecM4A, stream.Codec)

		head := make([]byte, len(init))
		_, openErr = io.ReadFull(stream.Body, head)
		require.NoError(t, openErr)
		assert.Equal(t, init, head, "the initialization section comes first")
		require.NoError(t, stream.Body.Close())
	}

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	reg, item := registered(src, soundcloudtest.OnlyAAC)
	reg.UseFFmpeg(ff != nil)

	dec, err := open.New(reg, ff, nil).Open(t.Context(), item)
	require.NoError(t, err)
	assert.InDelta(t, trackLength.Seconds(), played(t, dec).Seconds(), 0.15)
}

// TestOpenRefuses covers the tracks gofi does not play: a preview, refused from the streams
// answer and, once a listing named its access, without asking; a blocked track; one whose stream
// names a DRM key; a ref that is no track's URN; and a track SoundCloud does not have. No error
// holds a secret or a signed address.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	tests := []struct {
		// ref is the track's ref.
		ref string
		// err is the error expected.
		err error
	}{
		{ref: soundcloudtest.TrackURN(soundcloudtest.Teaser), err: ErrPreviewOnly},
		{ref: soundcloudtest.TrackURN(soundcloudtest.LockedAway), err: ErrUnavailable},
		{ref: soundcloudtest.TrackURN(soundcloudtest.Sealed), err: ErrDRM},
		{ref: soundcloudtest.TrackURN(999), err: ErrUnavailable},
		{ref: "soundcloud:tracks:1/../../me", err: ErrBadRef},
		{ref: soundcloudtest.PlaylistURN(soundcloudtest.RoadTrip), err: ErrBadRef},
	}

	for _, tt := range tests {
		_, err := src.Open(t.Context(), tt.ref)
		require.ErrorIs(t, err, tt.err, tt.ref)
		assertNoSecrets(t, err.Error())
	}

	_, err := src.Open(t.Context(), soundcloudtest.TrackURN(soundcloudtest.Sealed))
	require.ErrorIs(t, err, hls.ErrEncrypted)

	_, err = src.PlaylistTracks(t.Context(), LikesRef)
	require.NoError(t, err)

	asked := len(fake.Calls())

	_, err = src.Open(t.Context(), soundcloudtest.TrackURN(soundcloudtest.Teaser))
	require.ErrorIs(t, err, ErrPreviewOnly)
	_, err = src.Open(t.Context(), soundcloudtest.TrackURN(soundcloudtest.LockedAway))
	require.ErrorIs(t, err, ErrUnavailable)
	assert.Len(t, fake.Calls(), asked, "a listed preview or blocked track asks nothing")

	streams := slices.DeleteFunc(fake.Calls(), func(call string) bool { return !strings.HasSuffix(call, "/streams") })
	assert.NotEmpty(t, streams)
}
