// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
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
// encodings themselves stay without streams. It also covers a track without encodings.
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
