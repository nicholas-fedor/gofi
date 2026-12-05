// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWithLyrics covers the lyrics stream on the first file of an album's first track, keyed by
// the track's rating key, beside its audio stream. The encodings it was given stay as they were,
// and a second track or a track without files gets none.
func TestWithLyrics(t *testing.T) {
	t.Parallel()

	media := withStreams(fileMedia("330"), 1)

	lyrical := withLyrics(media, "330", 1)
	require.Len(t, lyrical[0].Part[0].Stream, 2)
	assert.Equal(t, fakeStream{
		Codec: lyricsCodec, Gain: "", AlbumGain: "", Peak: "", AlbumPeak: "", StreamType: streamLyrics, BitDepth: 0,
		SamplingRate: 0, ID: 330,
	}, lyrical[0].Part[0].Stream[1])
	assert.Len(t, media[0].Part[0].Stream, 1, "the encodings it was given stay as they were")

	assert.Equal(t, media, withLyrics(media, "331", 2))
	assert.Nil(t, withLyrics(nil, "330", 1))
}

// TestServeStream covers the server's lyrics streams: the LRC text of an album's first track, and
// 404 for its second track, an album, an unknown item and another extension.
func TestServeStream(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 0})

	assert.Equal(t, LyricsLRC(), get(t, fake, "/library/streams/330.lrc"))

	for _, path := range []string{"331.lrc", "320.lrc", "999.lrc", "330.txt"} {
		status, _ := send(t, fake, http.MethodGet, streamsPath+path, fake.ServerToken())
		assert.Equal(t, http.StatusNotFound, status, path)
	}
}
