// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
)

// TestLyricStream covers finding a track's lyrics stream among the streams of its files, past an
// audio stream and a file without streams, and a track without one.
func TestLyricStream(t *testing.T) {
	t.Parallel()

	audio := Stream{Codec: "flac", StreamType: streamAudio, ID: 1}
	lyrics := Stream{Codec: "lrc", StreamType: streamLyrics, ID: 7}
	track := Metadata{Media: []Media{
		{Part: []Part{{Key: "/p/1", Stream: nil}}},
		{Part: []Part{{Key: "/p/2", Stream: []Stream{audio, lyrics}}}},
	}}

	got, ok := track.LyricStream()
	assert.True(t, ok)
	assert.Equal(t, lyrics, got)

	got, ok = (&Metadata{Media: []Media{{Part: []Part{{Stream: []Stream{audio}}}}}}).LyricStream()
	assert.False(t, ok)
	assert.Equal(t, Stream{}, got)
}

// TestLyricsText covers fetching a lyrics stream's text from the fake server by the stream a
// track's metadata lists, and a stream the server does not have.
func TestLyricsText(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0}))

	items, err := server.Metadata(t.Context(), []string{"330"})
	require.NoError(t, err)
	require.Len(t, items, 1)

	stream, ok := items[0].LyricStream()
	require.True(t, ok)

	text, err := server.LyricsText(t.Context(), stream)
	require.NoError(t, err)
	assert.Equal(t, plextest.LyricsLRC(), text)

	_, err = server.LyricsText(t.Context(), Stream{Codec: "lrc", StreamType: streamLyrics, ID: 999})
	require.ErrorIs(t, err, ErrNotFound)
}

// TestLyricsTextPath covers the path a lyrics stream is fetched from, which is its ID with its
// codec as the extension, or with "txt" for an empty codec or one that cannot go in a path. A
// refused token passes on.
func TestLyricsTextPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		codec string
		want  string
	}{
		{codec: "lrc", want: "/library/streams/42.lrc"},
		{codec: "TXT", want: "/library/streams/42.TXT"},
		{codec: "", want: "/library/streams/42.txt"},
		{codec: "../x", want: "/library/streams/42.txt"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			server, asked := recordingServer(t)

			_, err := server.LyricsText(t.Context(), Stream{Codec: tt.codec, StreamType: streamLyrics, ID: 42})
			require.NoError(t, err)

			got := <-asked
			assert.Equal(t, tt.want, got.Path)
		})
	}

	_, err := cannedServer(t, http.StatusUnauthorized, "").LyricsText(t.Context(), Stream{ID: 1})
	require.ErrorIs(t, err, ErrExpired)
}
