// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// bothAccount returns a YouTube account that reads the cookies of Firefox's work profile and
// lists its playlists through a Google account, whose source is keyed youtube:1.
//
// Returns:
//   - accounts.Account: the account.
func bothAccount() accounts.Account {
	acct := googleAccount()
	acct.User = "nick"
	acct.Extra = map[string]string{"mode": "cookies+google", "browser": "firefox", "profile": "work"}

	return acct
}

// newBothSource returns the source of a YouTube account that reads the cookies of Firefox's work
// profile and lists its playlists through a Google account. The source runs the fake yt-dlp and
// reaches the fake Google.
//
// Parameters:
//   - t: the test.
//   - yt: the fake yt-dlp.
//   - api: the fake Google.
//
// Returns:
//   - *Source: the source.
func newBothSource(t *testing.T, yt *ytdlptest.Fake, api *googletest.Fake) *Source {
	t.Helper()

	acct := bothAccount()

	src, err := Connect(t.Context(), googleStore(t, &acct), &acct, yt.Runner(), api.Client(), Endpoints{})
	require.NoError(t, err)
	require.NotNil(t, src.session)

	return src
}

// bothRules are the fake yt-dlp's answers for a source with both ways: the lookup of a
// playlist's thumbnail, Watch later, History, any other playlist, and a search.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []ytdlptest.Rule: the rules.
func bothRules(t *testing.T) []ytdlptest.Rule {
	t.Helper()

	return []ytdlptest.Rule{
		{Match: "--playlist-end", Stdout: `{"_type": "playlist", "entries": []}` + "\n"},
		{Match: "list=WL", Cat: fixturePath(t, "watch-later.json")},
		{Match: "feed/history", Cat: fixturePath(t, "history.json")},
		{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")},
	}
}

// TestBothPlaylists covers a source with browser cookies and a Google account. Its playlists
// list through the Data API, with their counts. Watch later and History list through the cookies
// after the liked ones, without a run of yt-dlp. The videos and the art of the playlists the API
// listed come through the API. Watch later's and History's videos, and Watch later's art, come
// through yt-dlp with the cookies. Every run reads the cookies.
func TestBothPlaylists(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2, Items: 3})
	yt := ytdlptest.New(t, bothRules(t)...)
	src := newBothSource(t, yt, api)
	ctx := t.Context()

	page, err := src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, []string{
		links.LikedMusic, links.LikedVideos, links.WatchLater, links.History, googletest.PlaylistID(0), googletest.PlaylistID(1),
	}, refsOf(page.Items))
	assert.Equal(t, 6, page.Total)
	assert.Equal(t, 3, page.Items[0].Count, "Liked Music's count comes from the API")
	assert.Equal(t, 3, page.Items[4].Count, "the user's playlists come with their counts")
	assert.Equal(t, catalog.Playlist{
		Source: testKey, Ref: links.WatchLater, Title: "Watch later", Owner: "nick", Count: 0, Duration: 0,
	}, page.Items[2])
	assert.Empty(t, yt.Runs(t), "the listing runs no yt-dlp")

	for _, ref := range []string{links.LikedMusic, links.LikedVideos, googletest.PlaylistID(0)} {
		tracks, tracksErr := src.PlaylistTracks(ctx, ref)
		require.NoError(t, tracksErr, ref)
		assert.Len(t, tracks, 2, "%s through the API, without its private video", ref)
	}

	assert.Empty(t, yt.Runs(t), "the API's playlists run no yt-dlp")

	calls := len(api.Calls())

	for _, ref := range []string{links.WatchLater, links.History} {
		tracks, tracksErr := src.PlaylistTracks(ctx, ref)
		require.NoError(t, tracksErr, ref)
		assert.NotEmpty(t, tracks, ref)
	}

	own, err := src.artTarget(ctx, googletest.PlaylistID(0))
	require.NoError(t, err)
	assert.Contains(t, own, "i.ytimg.com/vi/"+googletest.PlaylistID(0), "the API's playlist has the API's art")
	assert.Len(t, yt.Runs(t), 2, "the API's art runs no yt-dlp")

	_, err = src.artTarget(ctx, links.WatchLater)
	require.NoError(t, err)
	assert.Len(t, api.Calls(), calls, "Watch later reaches no API, for its videos or its art")

	runs := yt.Runs(t)
	require.Len(t, runs, 3, "Watch later, History, and Watch later's art")
	assert.Equal(t, links.Home+"/playlist?list=WL", runs[0][len(runs[0])-1])
	assert.Equal(t, links.Home+"/feed/history", runs[1][len(runs[1])-1])
	assert.Contains(t, runs[2], "--playlist-end")

	_, err = src.Search(ctx, "night drive", catalog.KindAll, 5)
	require.NoError(t, err)

	for _, run := range yt.Runs(t) {
		assertCookies(t, run, testCookies)
		assert.NotContains(t, strings.Join(run, " "), googletest.RefreshToken)
	}
}

// TestBothLikedMusic covers Liked Music with both ways. It reads through the cookies when the API
// does not list it, and also when the API listed it but fails to read it. Liked Videos, which
// the API always reads, reports the API's failure.
func TestBothLikedMusic(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	unlisted := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 3, NoLikedMusic: true})
	yt := ytdlptest.New(t, bothRules(t)...)
	src := newBothSource(t, yt, unlisted)

	page, err := src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, []string{links.LikedMusic, links.LikedVideos, links.WatchLater, links.History, googletest.PlaylistID(0)},
		refsOf(page.Items), "Liked Music still leads the listing")
	assert.Zero(t, page.Items[0].Count, "the cookies' Liked Music has no count until it is opened")

	tracks, err := src.PlaylistTracks(ctx, links.LikedMusic)
	require.NoError(t, err)
	assert.Len(t, tracks, 2)

	runs := yt.Runs(t)
	require.Len(t, runs, 1)
	assert.Equal(t, "https://music.youtube.com/playlist?list=LM", runs[0][len(runs[0])-1])
	assertCookies(t, runs[0], testCookies)
	assert.False(t, slices.ContainsFunc(unlisted.Calls(), func(call string) bool {
		return strings.HasPrefix(call, "GET /youtube/v3/playlistItems")
	}), "the API is not asked for Liked Music's videos")

	failing := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 3})
	other := ytdlptest.New(t, bothRules(t)...)
	src = newBothSource(t, other, failing)

	_, err = src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 50})
	require.NoError(t, err)

	failing.Change(func(opts *googletest.Options) { opts.Disabled = true })

	tracks, err = src.PlaylistTracks(ctx, links.LikedMusic)
	require.NoError(t, err, "the cookies read Liked Music when the API fails to")
	assert.Len(t, tracks, 2)
	assert.Len(t, other.Runs(t), 1)

	_, err = src.PlaylistTracks(ctx, links.LikedVideos)
	require.ErrorIs(t, err, google.ErrAPIDisabled)
}

// TestBothDescribe covers the source test of a source with both ways: yt-dlp's version, both
// ways with the channel's name, and how many playlists it lists.
func TestBothDescribe(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 3})
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})
	src := newBothSource(t, yt, api)

	described, err := src.Describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19, cookies from Firefox (work) · Google account · nick, 7 playlists", described)
	assert.Equal(t, youtubelogin.ModeBoth, src.Login().Mode())
	assert.Nil(t, src.locked(), "the cookies' account judges what plays")
}
