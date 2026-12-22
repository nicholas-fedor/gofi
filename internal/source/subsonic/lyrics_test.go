// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// songTrack returns the track of a catalog song, by the song's ID, artist, and title.
//
// Parameters:
//   - id: the song's ID.
//   - artist: its artist.
//   - title: its title.
//
// Returns:
//   - *catalog.Track: the track.
func songTrack(id, artist, title string) *catalog.Track {
	return &catalog.Track{Source: serverKey, Ref: id, Artist: artist, Title: title}
}

// TestServerLyricsStructured covers a server with the songLyrics extension. A song with lyrics
// gets its synced set moved by the set's offset, a song without lyrics gets none, and a song the
// server does not have is unknown. The server is asked for its extensions once.
func TestServerLyricsStructured(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 2, OpenSubsonic: true})
	ctx := t.Context()
	words := subsonictest.CatalogLyrics()
	offset := subsonictest.CatalogLyricsOffset * time.Millisecond

	lyrics, err := server.Lyrics(ctx, songTrack("s1-1", "Artist 0", "Song 1-1"))
	require.NoError(t, err)
	assert.Equal(t, catalog.Lyrics{Lines: []catalog.LyricLine{
		{Text: words[0], Start: 0},
		{Text: words[1], Start: 2*time.Second - offset},
		{Text: words[2], Start: 3500*time.Millisecond - offset},
	}, Synced: true}, lyrics)

	none, err := server.Lyrics(ctx, songTrack("s1-2", "Artist 0", "Song 1-2"))
	require.NoError(t, err)
	assert.Equal(t, catalog.Lyrics{}, none)

	_, err = server.Lyrics(ctx, songTrack("s9-1", "", ""))
	require.ErrorIs(t, err, source.ErrUnknownTrack)
	require.ErrorIs(t, err, api.ErrNotFound)

	assert.Equal(t, 1, count.calls("/rest/getOpenSubsonicExtensions"))
	assert.Zero(t, count.calls("/rest/getLyrics"))
}

// TestServerLyricsPlain covers a server without the OpenSubsonic extensions. getLyrics finds the
// plain lyrics of a song by its artist and title, and none for another song. The server's refusal
// to list extensions is kept, so it is asked once.
func TestServerLyricsPlain(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 2})
	ctx := t.Context()

	lyrics, err := server.Lyrics(ctx, songTrack("s1-1", "Artist 0", "Song 1-1"))
	require.NoError(t, err)

	want := make([]catalog.LyricLine, 0, len(subsonictest.CatalogLyrics()))
	for _, words := range subsonictest.CatalogLyrics() {
		want = append(want, catalog.LyricLine{Text: words, Start: 0})
	}

	assert.Equal(t, catalog.Lyrics{Lines: want, Synced: false}, lyrics)

	none, err := server.Lyrics(ctx, songTrack("s1-2", "Artist 0", "Song 1-2"))
	require.NoError(t, err)
	assert.Equal(t, catalog.Lyrics{}, none)

	assert.Equal(t, 1, count.calls("/rest/getOpenSubsonicExtensions"))
	assert.Equal(t, 2, count.calls("/rest/getLyrics"))
	assert.Zero(t, count.calls("/rest/getLyricsBySongId"))
}

// TestServerLyricsFailures covers the calls behind a song's lyrics failing. A failed listing of the
// extensions records nothing, and the next fetch lists the extensions again. The failure of a
// getLyrics call is returned.
func TestServerLyricsFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	track := songTrack("s1-1", "Artist 0", "Song 1-1")

	listing, count := connected(t, subsonictest.Catalog{Albums: 2, OpenSubsonic: true})
	count.refuse("/rest/getOpenSubsonicExtensions")

	for range 2 {
		_, err := listing.Lyrics(ctx, track)
		require.Error(t, err)
	}

	assert.Equal(t, 2, count.calls("/rest/getOpenSubsonicExtensions"))

	plain, plainCount := connected(t, subsonictest.Catalog{Albums: 2})
	plainCount.refuse("/rest/getLyrics")

	lyrics, err := plain.Lyrics(ctx, track)
	require.Error(t, err)
	assert.Equal(t, catalog.Lyrics{}, lyrics)
}

// TestChosenLyrics covers the set of a song's lyrics gofi shows. That is the first synced set over
// a plain one ahead of it, or the first set when none is synced. No set or a set without lines
// gives none.
//
// A synced line that starts before the song starts with it.
func TestChosenLyrics(t *testing.T) {
	t.Parallel()

	plain := api.StructuredLyrics{Line: []api.LyricLine{{Value: "plain", Start: 0}}, Offset: 0, Synced: false}
	synced := api.StructuredLyrics{
		Line: []api.LyricLine{{Value: "early", Start: -50}, {Value: "late", Start: 1500}}, Offset: -500, Synced: true,
	}
	other := api.StructuredLyrics{Line: []api.LyricLine{{Value: "other", Start: 0}}, Offset: 0, Synced: false}

	tests := []struct {
		name string
		sets []api.StructuredLyrics
		want catalog.Lyrics
	}{
		{
			name: "synced over plain", sets: []api.StructuredLyrics{plain, synced},
			want: catalog.Lyrics{Lines: []catalog.LyricLine{
				{Text: "early", Start: 500 * time.Millisecond}, {Text: "late", Start: 2 * time.Second},
			}, Synced: true},
		},
		{
			name: "first plain", sets: []api.StructuredLyrics{plain, other},
			want: catalog.Lyrics{Lines: []catalog.LyricLine{{Text: "plain", Start: 0}}, Synced: false},
		},
		{name: "no set", sets: nil, want: catalog.Lyrics{}},
		{
			name: "no lines", sets: []api.StructuredLyrics{{Line: nil, Offset: 100, Synced: true}},
			want: catalog.Lyrics{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, chosenLyrics(tt.sets))
		})
	}
}
