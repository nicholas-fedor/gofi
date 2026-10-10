// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"io"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// testCookies is the browser and profile the tests' cookie accounts read.
const testCookies = "firefox:work"

// cookieAccount returns a YouTube account that reads the cookies of Firefox's work profile,
// whose source is keyed testKey.
//
// Returns:
//   - accounts.Account: the account.
func cookieAccount() accounts.Account {
	return accounts.Account{
		ID: 1, Kind: accounts.KindYouTube, Name: "yt", URL: Home,
		Extra: map[string]string{"mode": "cookies", "browser": "firefox", "profile": "work"},
	}
}

// newCookieSource returns the source of cookieAccount, which runs the fake and fetches from
// server.
//
// Parameters:
//   - t: the test.
//   - yt: the fake yt-dlp.
//   - server: the media server, or nil for a client that reaches nothing.
//
// Returns:
//   - *Source: the source.
func newCookieSource(t *testing.T, yt *fake, server *mediaServer) *Source {
	t.Helper()

	acct := cookieAccount()

	src, err := Connect(t.Context(), nil, &acct, yt.runner(), newTestSource(t, yt, server).http)
	require.NoError(t, err)

	return src
}

// TestCookiePlaylists covers the playlists of a cookie account: Liked Music and Liked Videos
// first, with the sizes the listing gives them, then the rest in YouTube's order, each once,
// named in its link alone or with the VL prefix of its browse page, without videos or entries
// that name no playlist. The first page lists afresh and the later pages read the same listing.
func TestCookiePlaylists(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")})
	src := newCookieSource(t, yt, nil)
	ctx := t.Context()

	first, err := src.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, 6, first.Total)
	assert.Equal(t, []sources.Playlist{
		{Source: testKey, Ref: LikedMusic, Title: "Liked Music", Owner: "", Count: 412, Duration: 0},
		{Source: testKey, Ref: LikedVideos, Title: "Liked Videos", Owner: "", Count: 1287, Duration: 0},
		{
			Source: testKey, Ref: "PLfakeLateNight00000000000000000001", Title: "Late Night Trip Hop", Owner: "nick",
			Count: 48, Duration: 0,
		},
	}, first.Items)

	second, err := src.Playlists(ctx, sources.ListQuery{Offset: 3, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, []string{"PLfakeKexp000000000000000000000002", "PLfakeWarp0000000000000000000000003", "WL"},
		refsOf(second.Items))
	assert.Equal(t, "Warp Records", second.Items[1].Owner)

	past, err := src.Playlists(ctx, sources.ListQuery{Offset: 9, Limit: 3})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 6, past.Total)

	require.Len(t, yt.runs(t), 1, "the later pages read the first page's listing")

	_, err = src.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 3})
	require.NoError(t, err)

	runs := yt.runs(t)
	require.Len(t, runs, 2, "the first page lists afresh")
	assertCookies(t, runs[0], testCookies)
	assert.Equal(t, Home+"/feed/playlists", runs[0][len(runs[0])-1])

	_, err = src.Playlists(ctx, sources.ListQuery{Offset: -1, Limit: 3})
	require.ErrorIs(t, err, ErrBadListQuery)

	_, err = src.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, ErrBadListQuery)
}

// TestCookieTracks covers the videos of a cookie account's playlists: Liked Music from YouTube
// Music's page, as yt-dlp reads it with the account's cookies, and Liked Videos from YouTube's.
func TestCookieTracks(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")})
	src := newCookieSource(t, yt, nil)

	for _, ref := range []string{LikedMusic, LikedVideos} {
		tracks, err := src.PlaylistTracks(t.Context(), ref)
		require.NoError(t, err)
		assert.Len(t, tracks, 2)
	}

	runs := yt.runs(t)
	require.Len(t, runs, 2)
	assert.Equal(t, "https://music.youtube.com/playlist?list=LM", runs[0][len(runs[0])-1])
	assert.Equal(t, Home+"/playlist?list=LL", runs[1][len(runs[1])-1])
}

// TestCookieViewer covers what a signed-in viewer plays that an anonymous one does not: a
// members-only video a search finds, and an age-restricted video a link names, which YouTube
// judges when the video opens. A placeholder for a video no one but its owner sees is left out
// either way.
func TestCookieViewer(t *testing.T) {
	t.Parallel()

	restricted := `{"id": "ageRestrict", "title": "Late Show", "channel": "Night TV", "availability": "needs_auth"}`
	rules := []fakeRule{
		{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		{Match: "search_query", Stdout: `{"entries": []}`},
		{Match: "ageRestrict", Stdout: restricted},
		{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")},
	}

	anonymous := newTestSource(t, newFake(t, rules...), nil)
	signedIn := newCookieSource(t, newFake(t, rules...), nil)
	ctx := t.Context()

	found, err := anonymous.Search(ctx, "night drive", 10)
	require.NoError(t, err)
	assert.Len(t, found.Tracks, 3)

	found, err = signedIn.Search(ctx, "night drive", 10)
	require.NoError(t, err)
	require.Len(t, found.Tracks, 4)
	assert.Equal(t, "memb3rsOnly", found.Tracks[3].Ref)

	_, _, err = anonymous.Link(ctx, "https://youtu.be/ageRestrict")
	require.ErrorIs(t, err, ErrUnavailable)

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
func trackRefs(tracks []sources.Track) []string {
	refs := make([]string, 0, len(tracks))
	for i := range tracks {
		refs = append(refs, tracks[i].Ref)
	}

	return refs
}

// TestCookiesEveryRun covers a cookie account end to end: every run that reaches YouTube, for
// a search, a link to a video and to a playlist, playing and seeking a video, a playlist's
// videos and its art, the playlists and the source test, carries the cookie option once, before "--", while
// asking yt-dlp for its version reads no cookies.
func TestCookiesEveryRun(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.webm")
	yt := newFake(t,
		fakeRule{Match: "--version", Stdout: "2026.08.19\n"},
		fakeRule{Match: "--output - --", Cat: fixturePath(t, "dash.webm")},
		fakeRule{Match: `{"format"`, Stdout: resolveOutput(t, "webm", len(data), true)},
		fakeRule{Match: "--print", Cat: fixturePath(t, "video.json")},
		fakeRule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")},
		fakeRule{Match: "search_query", Cat: fixturePath(t, "playlist-search.json")},
		fakeRule{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		fakeRule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")},
	)
	src := newCookieSource(t, yt, newMediaServer(t, data))
	ctx := t.Context()

	// The media server serves audio rather than an image, so only the lookup's run counts here.
	_, _, _ = src.Art(ctx, "PLfakeUnlistedPlaylist01") //nolint:dogsled // The run is what the test checks.

	_, err := src.Search(ctx, "night drive", 5)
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

	described, err := src.Describe(ctx)
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19, cookies from Firefox (work), 6 playlists", described)

	runs := yt.runs(t)
	require.GreaterOrEqual(t, len(runs), 11)
	assert.True(t, slices.ContainsFunc(runs, func(run []string) bool { return slices.Contains(run, "--playlist-end") }),
		"the art's lookup ran")

	for _, run := range runs {
		if slices.Contains(run, "--version") {
			assert.NotContains(t, run, "--cookies-from-browser")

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
func refsOf(playlists []sources.Playlist) []string {
	refs := make([]string, 0, len(playlists))
	for i := range playlists {
		refs = append(refs, playlists[i].Ref)
	}

	return refs
}
