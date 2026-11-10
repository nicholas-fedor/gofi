// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// searchRules returns the fake's answers to a search: the videos, then the playlists through
// rule, such as a playlist search that fails.
//
// Parameters:
//   - t: the test.
//   - playlists: the answer to the playlist search.
//
// Returns:
//   - []ytdlptest.Rule: the rules.
func searchRules(t *testing.T, playlists ytdlptest.Rule) []ytdlptest.Rule {
	t.Helper()

	playlists.Match = "results?search_query="

	return []ytdlptest.Rule{playlists, {Match: "ytsearch", Cat: fixturePath(t, "search.json")}}
}

// TestSearch covers a search. The videos come from ytsearch as tracks and the playlists from
// the search page's playlist filter. Both are asked at once, with the query after "--".
func TestSearch(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, searchRules(t, ytdlptest.Rule{Cat: fixturePath(t, "playlist-search.json")})...)

	found, err := newTestSource(t, yt, nil).Search(t.Context(), " night\tdrive ", catalog.KindAll, 10)
	require.NoError(t, err)

	assert.Len(t, found.Tracks, 3)
	assert.Len(t, found.Playlists, 2)
	assert.Empty(t, found.Albums)
	assert.Empty(t, found.Artists)

	runs := yt.Runs(t)

	terms := make([]string, 0, len(runs))
	for _, run := range runs {
		terms = append(terms, run[len(run)-1])
	}

	assert.ElementsMatch(t, []string{
		"ytsearch10:night drive", "https://www.youtube.com/results?search_query=night+drive&sp=EgIQAw%3D%3D",
	}, terms)
}

// TestSearchPlaylistsFail covers a playlist search that fails, and one that is slow, neither of
// which holds back the videos found.
func TestSearchPlaylistsFail(t *testing.T) {
	t.Parallel()

	for name, rule := range map[string]ytdlptest.Rule{
		"failed": {Exit: 1, Stderr: "ERROR: HTTP Error 429: Too Many Requests\n"},
		"slow":   {Sleep: "1m"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, searchRules(t, rule)...)
			start := time.Now()

			found, err := newTestSource(t, yt, nil).Search(t.Context(), "night drive", catalog.KindAll, 10)
			require.NoError(t, err)

			assert.Len(t, found.Tracks, 3)
			assert.Empty(t, found.Playlists)
			assert.Less(t, time.Since(start), 20*time.Second)
		})
	}
}

// TestSearchLimits covers a blank query, which asks nothing, and a limit past 50, which asks for
// 50. It also covers a video search that fails.
func TestSearchLimits(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, searchRules(t, ytdlptest.Rule{Stdout: "{}"})...)
	src := newTestSource(t, yt, nil)

	found, err := src.Search(t.Context(), " \n ", catalog.KindAll, 10)
	require.NoError(t, err)
	assert.Empty(t, found.Tracks)

	_, err = src.Search(t.Context(), "night drive", catalog.KindAll, 0)
	require.NoError(t, err)
	assert.Empty(t, yt.Runs(t))

	_, err = src.Search(t.Context(), "night drive", catalog.KindAll, 500)
	require.NoError(t, err)

	asked := false

	for _, run := range yt.Runs(t) {
		asked = asked || run[len(run)-1] == "ytsearch50:night drive"
	}

	assert.True(t, asked, "ytsearch50")

	failing := ytdlptest.New(t, ytdlptest.Rule{Match: "", Exit: 1, Stderr: "ERROR: Unable to download API page\n"})

	_, err = newTestSource(t, failing, nil).Search(t.Context(), "night drive", catalog.KindAll, 10)
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "search: yt-dlp: "))
}

// TestLink covers pasting links:
//   - a YouTube Music song reads its metadata from the music host.
//   - a playlist lists its videos.
//   - a video in a mix starts the mix at that video.
func TestLink(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--print", Cat: fixturePath(t, "video.json")},
		ytdlptest.Rule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")},
	)
	src := newTestSource(t, yt, nil)

	tracks, start, err := src.Link(t.Context(), "https://music.youtube.com/watch?v=Xb1-3_zQ0aA&si=x")
	require.NoError(t, err)
	require.Len(t, tracks, 1)
	assert.Zero(t, start)
	assert.Equal(t, "Night Drive", tracks[0].Title)
	assert.Equal(t, "Coastline", tracks[0].Album)

	tracks, start, err = src.Link(t.Context(), "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)
	assert.Len(t, tracks, 2)
	assert.Zero(t, start)

	tracks, start, err = src.Link(t.Context(), "https://www.youtube.com/watch?v=Hw7-lights0&list=RDHw7-lights0")
	require.NoError(t, err)
	assert.Equal(t, "Hw7-lights0", tracks[start].Ref)

	runs := yt.Runs(t)
	require.Len(t, runs, 3)
	assert.Equal(t, "https://music.youtube.com/watch?v=Xb1-3_zQ0aA", runs[0][len(runs[0])-1])
	assert.Equal(t, "https://www.youtube.com/watch?v=Hw7-lights0&list=RDHw7-lights0", runs[2][len(runs[2])-1])
}

// TestLinkFails covers a link to another site, which runs nothing, a video that cannot play,
// and a failed run.
func TestLinkFails(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "upc0mingLiv", Stdout: `{"id": "upc0mingLiv", "title": "Soon", "live_status": "is_upcoming"}`},
		ytdlptest.Rule{Match: "", Exit: 1, Stderr: "ERROR: [youtube:tab] PLx: The playlist does not exist.\n"},
	)
	src := newTestSource(t, yt, nil)

	_, _, err := src.Link(t.Context(), "https://vimeo.com/123")
	require.ErrorIs(t, err, links.ErrNotYouTube)
	assert.Empty(t, yt.Runs(t))

	_, _, err = src.Link(t.Context(), "https://youtu.be/upc0mingLiv")
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)

	_, _, err = src.Link(t.Context(), "https://www.youtube.com/playlist?list=PLmissing00")
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)

	_, _, err = src.Link(t.Context(), "https://youtu.be/nTR4o5Qy9dk")
	require.Error(t, err)
}

// TestSearchKind covers a search for one kind alone, as a find asks:
//   - playlists run the playlist search alone.
//   - tracks run the video search alone.
//   - every kind runs both.
//   - artists and albums, which YouTube's search does not find, run nothing, and nor does an
//     empty query.
func TestSearchKind(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		query     string
		terms     []string
		kind      catalog.Kind
		tracks    int
		playlists int
	}{
		{
			name: "playlists", query: "night drive", kind: catalog.KindPlaylists, tracks: 0, playlists: 2,
			terms: []string{"https://www.youtube.com/results?search_query=night+drive&sp=EgIQAw%3D%3D"},
		},
		{
			name: "tracks", query: "night drive", kind: catalog.KindTracks, tracks: 3, playlists: 0,
			terms: []string{"ytsearch10:night drive"},
		},
		{
			name: "all", query: "night drive", kind: catalog.KindAll, tracks: 3, playlists: 2,
			terms: []string{
				"ytsearch10:night drive", "https://www.youtube.com/results?search_query=night+drive&sp=EgIQAw%3D%3D",
			},
		},
		{name: "artists", query: "night drive", kind: catalog.KindArtists, tracks: 0, playlists: 0, terms: nil},
		{name: "albums", query: "night drive", kind: catalog.KindAlbums, tracks: 0, playlists: 0, terms: nil},
		{name: "empty query", query: " \t", kind: catalog.KindPlaylists, tracks: 0, playlists: 0, terms: nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, searchRules(t, ytdlptest.Rule{Cat: fixturePath(t, "playlist-search.json")})...)

			found, err := newTestSource(t, yt, nil).Search(t.Context(), test.query, test.kind, 10)
			require.NoError(t, err)

			assert.Len(t, found.Tracks, test.tracks)
			assert.Len(t, found.Playlists, test.playlists)
			assert.Empty(t, found.Albums)
			assert.Empty(t, found.Artists)

			terms := make([]string, 0, len(test.terms))
			for _, run := range yt.Runs(t) {
				terms = append(terms, run[len(run)-1])
			}

			assert.ElementsMatch(t, test.terms, terms)
		})
	}
}

// TestSearchKindFails covers a search for one kind whose run fails. The failure comes back, so
// a find shows it rather than no matches.
func TestSearchKindFails(t *testing.T) {
	t.Parallel()

	const tooMany = "ERROR: HTTP Error 429: Too Many Requests\n"

	for _, kind := range []catalog.Kind{catalog.KindPlaylists, catalog.KindTracks} {
		t.Run(kind.String(), func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, ytdlptest.Rule{Match: "results?search_query=", Exit: 1, Stderr: tooMany},
				ytdlptest.Rule{Match: "ytsearch", Exit: 1, Stderr: tooMany})

			found, err := newTestSource(t, yt, nil).Search(t.Context(), "night drive", kind, 10)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "429")
			assert.Empty(t, found.Tracks)
			assert.Empty(t, found.Playlists)
		})
	}
}
