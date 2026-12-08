// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFilePart covers a generated track's file, which streams from a part key made from the
// track's ID.
func TestFilePart(t *testing.T) {
	t.Parallel()

	assert.Equal(t, fakePart{Key: "/library/parts/330/1/file.flac", Container: "flac", Size: trackSize}, filePart("330"))
}

// TestWithStreams covers adding the audio stream to every file of a copy of a track's
// encodings. The copy keeps their codec and bitrate and gets a gain of the track's own. The
// encodings themselves still have no streams. It also covers a track without encodings.
func TestWithStreams(t *testing.T) {
	t.Parallel()

	media := fileMedia("330")
	streamed := withStreams(media, 1)

	require.Len(t, streamed, 1)
	assert.Equal(t, "flac", streamed[0].AudioCodec)
	assert.Equal(t, 1011, media[0].Bitrate, "listings carry the bitrate")
	assert.Equal(t, 1011, streamed[0].Bitrate)
	require.Len(t, streamed[0].Part, 1)
	assert.Equal(t, []fakeStream{{
		Codec: "flac", StreamType: 2, BitDepth: 16, SamplingRate: 44100, Gain: "-7.10", AlbumGain: "-6.50", Peak: "0.98",
		AlbumPeak: "1",
	}}, streamed[0].Part[0].Stream)
	assert.Nil(t, media[0].Part[0].Stream, "the listed encodings keep no streams")
	assert.Equal(t, "-8.10", withStreams(media, 2)[0].Part[0].Stream[0].Gain, "the second track's gain is its own")
	assert.Nil(t, withStreams(nil, 1))
}

// TestRanged covers the parts read by byte ranges. Each sends the range asked for and records
// the request's Range header. The dropping part sends a third of its file when asked for the
// whole, and records nothing then. The WAV part is a whole WAV file.
func TestRanged(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	for _, part := range []string{WAVPart, OggPart, DroppingPart} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL()+part, http.NoBody)
		require.NoError(t, err)

		req.Header.Set("X-Plex-Client-Identifier", testClient)
		req.Header.Set("X-Plex-Token", fake.ServerToken())
		req.Header.Set("Range", "bytes=0-3")

		resp, err := fake.server.Client().Do(req)
		require.NoError(t, err)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.Equal(t, http.StatusPartialContent, resp.StatusCode, part)
		assert.Len(t, body, 4, part)
	}

	assert.Equal(t, []string{"bytes=0-3", "bytes=0-3", "bytes=0-3"}, fake.Ranges())
	assert.Equal(t, []byte{0, 1, 2}, DroppingFile()[:3])
	assert.Len(t, wavFile(), 44+rangedFrames)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL()+DroppingPart, http.NoBody)
	require.NoError(t, err)

	req.Header.Set("X-Plex-Client-Identifier", testClient)
	req.Header.Set("X-Plex-Token", fake.ServerToken())

	resp, err := fake.server.Client().Do(req)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, resp.Body.Close())
	require.Error(t, err, "the connection drops before the whole file")
	assert.Equal(t, DroppingFile()[:len(DroppingFile())/3], body)
	assert.Len(t, fake.Ranges(), 3, "a request for the whole dropping file records nothing")
}
