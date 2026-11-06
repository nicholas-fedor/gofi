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
//   - *source.Registry: the registry.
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

	length, _ := media.FrameTime(int64(frames), int(dec.Format.SampleRate))

	return length
}

// findFFmpeg returns ffmpeg, which decodes SoundCloud's AAC, or skips the test where it is not
// installed.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *ffmpeg.Decoder: ffmpeg.
func findFFmpeg(t *testing.T) *ffmpeg.Decoder {
	t.Helper()

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	return ff
}

// TestOpenHLS covers a track that plays through AAC over HLS:
//   - the stream link resolves with the token on the API's host.
//   - the CDN serves the segments without the token.
//   - 160 kbit/s comes before the 96 kbit/s the track also has.
//
// With ffmpeg installed, the whole track plays.
func TestOpenHLS(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	stream, err := src.Open(t.Context(), soundcloudtest.TrackURN(soundcloudtest.NightDrive))
	require.NoError(t, err)

	_, err = io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	assert.Contains(t, fake.CDNCalls(), "GET /media/aac160/aac-0.m4s")
	assert.Contains(t, fake.CDNCalls(), "GET /media/aac160/aac-1.m4s")
	assert.NotContains(t, fake.CDNCalls(), "GET /media/aac96/aac-0.m4s")
	assert.Zero(t, fake.Leaks(), "the CDN never sees the token")

	reg, item := registered(src, soundcloudtest.NightDrive)

	dec, err := open.New(reg, findFFmpeg(t), nil).Open(t.Context(), item)
	require.NoError(t, err)
	assert.InDelta(t, trackLength.Seconds(), played(t, dec).Seconds(), 0.15)
}

// TestOpenAtHLS covers a seek in an HLS track. The stream starts at the segment that holds the
// new position, which it reports. With ffmpeg installed, the registry decodes from there to the
// position exactly.
func TestOpenAtHLS(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)
	ref := soundcloudtest.TrackURN(soundcloudtest.NightDrive)

	stream, err := src.OpenAt(t.Context(), ref, 2500*time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, 2020136*time.Microsecond, stream.Start, "the second segment's start")
	assert.InDelta(t, trackLength.Seconds(), stream.Length.Seconds(), 0.1)
	require.NoError(t, stream.Body.Close())
	assert.NotContains(t, fake.CDNCalls(), "GET /media/aac160/aac-0.m4s", "the first segment is not fetched")

	reg, item := registered(src, soundcloudtest.NightDrive)

	dec, start, err := open.New(reg, findFFmpeg(t), nil).OpenAt(t.Context(), item, 2500*time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, 2500*time.Millisecond, start)
	assert.InDelta(t, 1.5, played(t, dec).Seconds(), 0.15)
}

// TestOpenAAC covers tracks that have AAC over HLS alone, at 160 or 96 kbit/s. The stream sends
// the fragmented MP4's initialization section, then its segments, named .m4a for ffmpeg. With
// ffmpeg installed, it decodes the whole track.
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

	reg, item := registered(src, soundcloudtest.OnlyAAC)

	dec, err := open.New(reg, findFFmpeg(t), nil).Open(t.Context(), item)
	require.NoError(t, err)
	assert.InDelta(t, trackLength.Seconds(), played(t, dec).Seconds(), 0.15)
}

// TestOpenRefuses covers the tracks gofi does not play:
//   - a preview, refused from the streams answer, and without asking once a listing named its
//     access.
//   - a blocked track.
//   - a track whose stream names a DRM key.
//   - a ref that is no track's URN.
//   - a track SoundCloud does not have.
//
// No error holds a secret or a signed address.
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
