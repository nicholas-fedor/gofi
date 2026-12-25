// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// testCookies is the browser and profile the tests' cookie accounts read.
const testCookies = "firefox:work"

// cookieAccount returns a YouTube account that reads the cookies of Firefox's work profile, whose
// source is keyed youtube:1.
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
//   - server: the media server, or nil for a client that fails every request.
//
// Returns:
//   - *service: the source.
func newCookieSource(t *testing.T, yt *ytdlptest.Fake, server *youtubetest.Media) *service {
	t.Helper()

	acct := cookieAccount()

	src, err := connect(t.Context(), nil, &acct, yt.Runner(), testClient(t, server), Endpoints{})
	require.NoError(t, err)

	return src
}

// TestCookieTracks covers the videos of a cookie account's playlists. Liked Music comes from
// YouTube Music's page and Liked Videos from YouTube's.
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

// TestCookieViewer covers what a signed-in viewer plays that an anonymous one does not. That is a
// members-only video a search finds, and an age-restricted video a link names, which YouTube judges
// when the video opens.
//
// A placeholder for a video no one but its owner sees is left out either way.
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
	require.ErrorIs(t, err, refusal.ErrUnavailable)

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

// TestCookiesEveryRun covers a cookie account end to end.
//
// Every run that contacts YouTube has the cookie option once, before "--". Those runs are a search,
// a link to a video and to a playlist, a playlist's videos and its art, Watch later and History,
// the playlists, and the source test.
//
// Asking yt-dlp for its version reads no cookies, and neither do the resolves of playing and
// seeking a video that plays without cookies, whose media gofi then fetches itself.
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

	// The media server serves audio rather than an image, so only the run of the art lookup counts.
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

	found, err := src.verify(ctx)
	require.NoError(t, err)
	assert.Equal(t, "only through yt-dlp 2026.08.19, cookies from Firefox (work), 7 playlists", found.summary("2026.08.19"))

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
		checked := strings.Contains(run[len(run)-1], "jNQXAC9IVRw")
		if slices.Contains(run, "--version") || slices.Contains(run, template) && !checked {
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

// bothAccount returns a YouTube account that reads the cookies of Firefox's work profile and lists
// its playlists through a Google account, whose source is keyed youtube:1.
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
//   - *service: the source.
func newBothSource(t *testing.T, yt *ytdlptest.Fake, api *googletest.Fake) *service {
	t.Helper()

	acct := bothAccount()

	src, err := connect(t.Context(), googleStore(t, &acct), &acct, yt.Runner(), api.Client(), Endpoints{})
	require.NoError(t, err)
	require.NotNil(t, src.session)

	return src
}

// bothRules are the fake yt-dlp's answers for a source with both ways. They answer the lookup of a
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

// TestBothWithoutChannel covers a source with browser cookies and a Google account that has no
// YouTube channel, such as one whose channel is a Brand Account's.
//
// The Data API reads only the channel. The listing comes from the browser's session, and the
// playlists' videos through yt-dlp with the cookies.
func TestBothWithoutChannel(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Playlists: 2, Items: 3})
	yt := ytdlptest.New(t, slices.Concat(
		[]ytdlptest.Rule{{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")}}, bothRules(t),
	)...)
	src := newBothSource(t, yt, api)
	ctx := t.Context()

	page, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Equal(t, 7, page.Total, "the browser session's playlists")
	assert.Equal(t, "PLfakeLateNight00000000000000000001", page.Items[4].Ref)
	assert.Equal(t, []string{"POST /token", "GET /youtube/v3/channels"}, api.Calls(), "the API reads only the channel")

	_, err = src.PlaylistTracks(ctx, page.Items[4].Ref)
	require.NoError(t, err)
	assert.Len(t, api.Calls(), 2, "a playlist's videos come through yt-dlp")

	for _, run := range yt.Runs(t) {
		assertCookies(t, run, testCookies)
	}
}

// TestBothPlaylists covers a source with browser cookies and a Google account.
//
// Its playlists list through the Data API, with their counts. Watch later and History list through
// the cookies after the liked ones, without a run of yt-dlp.
//
// The videos and the art of the playlists the API listed come through the API. The videos of Watch
// later and of History, and the art of Watch later, come through yt-dlp with the cookies, which
// every run reads.
func TestBothPlaylists(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2, Items: 3})
	yt := ytdlptest.New(t, bothRules(t)...)
	src := newBothSource(t, yt, api)
	ctx := t.Context()

	page, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Equal(t, []string{
		links.LikedMusic, links.LikedVideos, links.WatchLater, links.History, googletest.PlaylistID(0), googletest.PlaylistID(1),
	}, refsOf(page.Items))
	assert.Equal(t, 6, page.Total)
	assert.Equal(t, 3, page.Items[0].Count, "Liked Music's count comes from the API")
	assert.Equal(t, 3, page.Items[4].Count, "the user's playlists come with their counts")
	assert.Equal(t, catalog.Playlist{
		Source: testKey, Ref: links.WatchLater, Title: "Watch later", Owner: "nick", Count: 0, Duration: 0,
		Smart: false, ReadOnly: false,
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
// does not list it, and also when the API listed it but fails to read it. Liked Videos reports the
// API's failure because the API always reads it.
func TestBothLikedMusic(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	unlisted := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 3, NoLikedMusic: true})
	yt := ytdlptest.New(t, bothRules(t)...)
	src := newBothSource(t, yt, unlisted)

	page, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistSourceOrder})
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

	_, err = src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)

	failing.Change(func(opts *googletest.Options) { opts.Disabled = true })

	tracks, err = src.PlaylistTracks(ctx, links.LikedMusic)
	require.NoError(t, err, "the cookies read Liked Music when the API fails to")
	assert.Len(t, tracks, 2)
	assert.Len(t, other.Runs(t), 1)

	_, err = src.PlaylistTracks(ctx, links.LikedVideos)
	require.ErrorIs(t, err, signin.ErrAPIDisabled)
	require.ErrorContains(t, err, "the YouTube Data API v3 is not enabled in the Google Cloud project")
}

// TestBothCheck covers the source test of a source with both ways, which gives yt-dlp's version,
// both ways with the channel's name, and how many playlists it lists. A second test asks again.
func TestBothCheck(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 3})
	src := newBothSource(t, ytdlptest.New(t, workingRules(t)...), api)

	found, err := src.verify(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "only through yt-dlp 2026.08.19, cookies from Firefox (work) · Google account · nick, 7 playlists",
		found.summary("2026.08.19"))
	assert.NotNil(t, src.login.Cookies)
	assert.True(t, src.login.Google)
	assert.Nil(t, src.locked(), "the cookies' account judges what plays")

	calls := len(api.Calls())

	_, err = src.verify(t.Context())
	require.NoError(t, err)
	assert.Greater(t, len(api.Calls()), calls, "each test asks again")
}

// TestPlaylistRoutes covers a playlist that a new listing leaves out, such as one the user deleted. The Data
// API reads its videos until the new listing is kept. That holds while the listing is read, and after a refresh
// drops it and it is read again.
func TestPlaylistRoutes(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2, Items: 3})
	src := newGoogleSource(t, ytdlptest.New(t), api)
	left := googletest.PlaylistID(1)

	_, err := src.Playlists(t.Context(), sourcesQuery())
	require.NoError(t, err)
	require.True(t, src.viaAPI(left))

	api.Change(func(opts *googletest.Options) { opts.Playlists = 1 })

	reads := 0

	listed, err := src.library.Renew(t.Context(), func(ctx context.Context) (library, error) {
		found, readErr := src.listing(ctx)
		assert.True(t, src.viaAPI(left), "the listing that has the playlist is still kept")

		reads++
		if reads == 1 {
			src.library.Forget()
		}

		return found, readErr
	})
	require.NoError(t, err)
	assert.Equal(t, 2, reads)
	assert.NotContains(t, refsOf(listed.playlists), left)
	assert.False(t, src.viaAPI(left), "the new listing is kept")
}

// keptListing returns a listing a Google account's source might keep. It has Liked Music, Liked
// Videos, and Watch later and then three playlists the user made, in YouTube's order. Their names
// and their counts each give a different order.
//
// Returns:
//   - []catalog.Playlist: the listing.
func keptListing() []catalog.Playlist {
	return []catalog.Playlist{
		{Source: testKey, Ref: links.LikedMusic, Title: "Liked Music", Count: 3, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: links.LikedVideos, Title: "Liked Videos", Count: 90, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: links.WatchLater, Title: "Watch later", Count: 1, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: "PLb", Title: "beta", Count: 5, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: "PLa", Title: "Alpha", Count: 2, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: "PLc", Title: "gamma", Count: 7, Smart: false, ReadOnly: false},
	}
}

// TestPlaylistOrders covers the orders a YouTube account's playlists list in.
//
// A Google account's list in YouTube's order, by name, or the most videos first. One read through
// browser cookies alone lists in YouTube's order or by name. The playlists YouTube keeps for the
// account are always listed first, in YouTube's order, and the orders gofi sorts in apply to the
// rest.
//
// Any other order is refused before the listing is read.
func TestPlaylistOrders(t *testing.T) {
	t.Parallel()

	withGoogle := newGoogleSource(t, ytdlptest.New(t), googletest.New(t, &googletest.Options{Channel: "nick"}))
	withCookies := newCookieSource(t, ytdlptest.New(t), nil)

	assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName, catalog.PlaylistTracks},
		withGoogle.playlistSorts())
	assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName}, withCookies.playlistSorts())

	// tests lists each source and order with the refs it lists past the first.
	tests := []struct {
		// src is the source.
		src *service
		// name names the case.
		name string
		// want are the refs past the first, in order.
		want []string
		// order is what the page is asked for in.
		order catalog.PlaylistSort
	}{
		{
			src: withGoogle, name: "source order", order: catalog.PlaylistSourceOrder,
			want: []string{links.LikedVideos, links.WatchLater, "PLb", "PLa", "PLc"},
		},
		{
			src: withGoogle, name: "name", order: catalog.PlaylistName,
			want: []string{links.LikedVideos, links.WatchLater, "PLa", "PLb", "PLc"},
		},
		{
			src: withGoogle, name: "videos", order: catalog.PlaylistTracks,
			want: []string{links.LikedVideos, links.WatchLater, "PLc", "PLb", "PLa"},
		},
		{
			src: withCookies, name: "cookies by name", order: catalog.PlaylistName,
			want: []string{links.LikedVideos, links.WatchLater, "PLa", "PLb", "PLc"},
		},
	}

	for _, src := range []*service{withGoogle, withCookies} {
		_, err := src.library.Load(t.Context(), func(context.Context) (library, error) {
			return library{playlists: keptListing()}, nil
		})
		require.NoError(t, err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := tt.src.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 1, Limit: 10, Sort: tt.order})
			require.NoError(t, err)
			assert.Equal(t, 6, page.Total)
			assert.Equal(t, tt.want, refsOf(page.Items))
		})
	}

	for src, order := range map[*service]catalog.PlaylistSort{withGoogle: catalog.PlaylistAdded, withCookies: catalog.PlaylistTracks} {
		_, err := src.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 1, Limit: 10, Sort: order})
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort, order.String())
	}
}
