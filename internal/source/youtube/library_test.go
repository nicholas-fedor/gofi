// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"io"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// testCookies is the browser and profile the tests' cookie accounts read.
const testCookies = "firefox:work"

// cookieAccount returns a YouTube account that reads the cookies of Firefox's work profile,
// whose source is keyed youtube:1.
//
// Returns:
//   - accounts.Account: the account.
func cookieAccount() accounts.Account {
	return accounts.Account{
		ID: 1, Kind: accounts.KindYouTube, Name: "yt", URL: links.Home,
		Extra: map[string]string{"mode": "cookies", "browser": "firefox", "profile": "work"},
	}
}

// newCookieSource returns the source of a YouTube account keyed youtube:1 that reads the cookies
// of Firefox's work profile. The source runs the fake and fetches from server.
//
// Parameters:
//   - t: the test.
//   - yt: the fake yt-dlp.
//   - server: the media server, or nil for a client that reaches nothing.
//
// Returns:
//   - *Source: the source.
func newCookieSource(t *testing.T, yt *ytdlptest.Fake, server *youtubetest.Media) *Source {
	t.Helper()

	acct := cookieAccount()

	src, err := Connect(t.Context(), nil, &acct, yt.Runner(), testClient(t, server), Endpoints{})
	require.NoError(t, err)

	return src
}

// TestCookieTracks covers the videos of a cookie account's playlists: Liked Music from YouTube
// Music's page, as yt-dlp reads it with the account's cookies, and Liked Videos from YouTube's.
func TestCookieTracks(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")})
	src := newCookieSource(t, yt, nil)

	for _, ref := range []string{links.LikedMusic, links.LikedVideos} {
		tracks, err := src.PlaylistTracks(t.Context(), ref)
		require.NoError(t, err)
		assert.Len(t, tracks, 2)
	}

	runs := yt.Runs(t)
	require.Len(t, runs, 2)
	assert.Equal(t, "https://music.youtube.com/playlist?list=LM", runs[0][len(runs[0])-1])
	assert.Equal(t, links.Home+"/playlist?list=LL", runs[1][len(runs[1])-1])
}

// TestCookieViewer covers what a signed-in viewer plays that an anonymous one does not: a
// members-only video a search finds, and an age-restricted video a link names, which YouTube
// judges when the video opens. A placeholder for a video no one but its owner sees is left out
// either way.
func TestCookieViewer(t *testing.T) {
	t.Parallel()

	restricted := `{"id": "ageRestrict", "title": "Late Show", "channel": "Night TV", "availability": "needs_auth"}`
	rules := []ytdlptest.Rule{
		{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		{Match: "search_query", Stdout: `{"entries": []}`},
		{Match: "ageRestrict", Stdout: restricted},
		{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")},
	}

	anonymous := newTestSource(t, ytdlptest.New(t, rules...), nil)
	signedIn := newCookieSource(t, ytdlptest.New(t, rules...), nil)
	ctx := t.Context()

	found, err := anonymous.Search(ctx, "night drive", catalog.KindAll, 10)
	require.NoError(t, err)
	assert.Len(t, found.Tracks, 3)

	found, err = signedIn.Search(ctx, "night drive", catalog.KindAll, 10)
	require.NoError(t, err)
	require.Len(t, found.Tracks, 4)
	assert.Equal(t, "memb3rsOnly", found.Tracks[3].Ref)

	_, _, err = anonymous.Link(ctx, "https://youtu.be/ageRestrict")
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)

	tracks, _, err := signedIn.Link(ctx, "https://youtu.be/ageRestrict")
	require.NoError(t, err)
	assert.Equal(t, "Late Show", tracks[0].Title)

	listed, err := signedIn.PlaylistTracks(ctx, "PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)
	assert.Equal(t, []string{"nTR4o5Qy9dk", "Hw7-lights0"}, trackRefs(listed), "the private placeholder is left out")
}

// trackRefs returns the refs of tracks.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []string: their refs, in order.
func trackRefs(tracks []catalog.Track) []string {
	refs := make([]string, 0, len(tracks))
	for i := range tracks {
		refs = append(refs, tracks[i].Ref)
	}

	return refs
}

// TestCookiesEveryRun covers a cookie account end to end. Every run that reaches YouTube
// carries the cookie option once, before "--". Those runs are a search, a link to a video and
// to a playlist, a playlist's videos and its art, Watch later and History, the playlists and the
// source test. Asking yt-dlp for its version reads no cookies. Nor do the resolves of playing
// and seeking a video that plays without cookies, whose media gofi then fetches itself.
func TestCookiesEveryRun(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"},
		ytdlptest.Rule{Match: "--output - --", Cat: audioFixturePath(t, "dash.webm")},
		ytdlptest.Rule{Match: `{"video"`, Stdout: youtubetest.ResolveOutput(t, "webm", len(data))},
		ytdlptest.Rule{Match: "--print", Cat: fixturePath(t, "video.json")},
		ytdlptest.Rule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")},
		ytdlptest.Rule{Match: "feed/history", Cat: fixturePath(t, "history.json")},
		ytdlptest.Rule{Match: "list=WL", Cat: fixturePath(t, "watch-later.json")},
		ytdlptest.Rule{Match: "search_query", Cat: fixturePath(t, "playlist-search.json")},
		ytdlptest.Rule{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		ytdlptest.Rule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")},
	)
	src := newCookieSource(t, yt, youtubetest.NewMedia(t, data))
	ctx := t.Context()

	// The media server serves audio rather than an image, so only the lookup's run counts here.
	_, _, _ = src.Art(ctx, "PLfakeUnlistedPlaylist01") //nolint:dogsled // The run is what the test checks.

	_, err := src.Search(ctx, "night drive", catalog.KindAll, 5)
	require.NoError(t, err)

	_, _, err = src.Link(ctx, "https://youtu.be/dQw4w9WgXcQ")
	require.NoError(t, err)

	_, _, err = src.Link(ctx, "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)

	stream, err := src.Open(ctx, "dQw4w9WgXcQ")
	require.NoError(t, err)

	_, err = io.Copy(io.Discard, stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	sought, err := src.OpenAt(ctx, "dQw4w9WgXcQ", testLength/2)
	require.NoError(t, err)
	require.NoError(t, sought.Body.Close())

	_, err = src.PlaylistTracks(ctx, "PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)

	for _, ref := range []string{links.WatchLater, links.History} {
		_, err = src.PlaylistTracks(ctx, ref)
		require.NoError(t, err, ref)
	}

	described, err := src.Describe(ctx)
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19, cookies from Firefox (work), 7 playlists", described)

	runs := yt.Runs(t)
	require.GreaterOrEqual(t, len(runs), 12)
	assert.True(t, slices.ContainsFunc(runs, func(run []string) bool { return slices.Contains(run, "--playlist-end") }),
		"the art's lookup ran")

	for _, page := range []string{links.Home + "/playlist?list=WL", links.Home + "/feed/history"} {
		assert.True(t, slices.ContainsFunc(runs, func(run []string) bool { return run[len(run)-1] == page }),
			"%s was listed", page)
	}

	resolve := ytdlp.Args{}.Resolve("", "")
	template := resolve[slices.Index(resolve, "--print")+1]

	for _, run := range runs {
		if slices.Contains(run, "--version") || slices.Contains(run, template) {
			assert.NotContains(t, run, "--cookies-from-browser", "versions and playback resolves read no cookies")

			continue
		}

		assertCookies(t, run, testCookies)
	}
}

// refsOf returns the refs of playlists.
//
// Parameters:
//   - playlists: the playlists.
//
// Returns:
//   - []string: their refs, in order.
func refsOf(playlists []catalog.Playlist) []string {
	refs := make([]string, 0, len(playlists))
	for i := range playlists {
		refs = append(refs, playlists[i].Ref)
	}

	return refs
}
