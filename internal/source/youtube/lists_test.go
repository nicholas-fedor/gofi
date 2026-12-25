// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
)

// TestCookiePlaylists covers the playlists of a cookie account.
//
// Liked Music, Liked Videos, Watch later, and History come first, with the sizes the listing gives
// them. The rest follow once each in YouTube's order, whether the listing identifies one by its
// link alone or with the VL prefix of its browse page. Videos and entries that name no playlist are
// left out.
//
// Watch later is not listed twice even though the listing names it. Every page reads the same listing
// until the source forgets it.
func TestCookiePlaylists(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")})
	src := newCookieSource(t, yt, nil)
	ctx := t.Context()

	first, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 4, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Equal(t, 7, first.Total)
	assert.Equal(t, []catalog.Playlist{
		{Source: testKey, Ref: links.LikedMusic, Title: "Liked Music", Owner: "", Count: 412, Duration: 0, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: links.LikedVideos, Title: "Liked Videos", Owner: "", Count: 1287, Duration: 0, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: links.WatchLater, Title: "Watch later", Owner: "", Count: 5, Duration: 0, Smart: false, ReadOnly: false},
		{Source: testKey, Ref: links.History, Title: "History", Owner: "", Count: 0, Duration: 0, Smart: false, ReadOnly: false},
	}, first.Items)

	second, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 4, Limit: 4, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"PLfakeLateNight00000000000000000001", "PLfakeKexp000000000000000000000002", "PLfakeWarp0000000000000000000000003",
	}, refsOf(second.Items))
	assert.Equal(t, "nick", second.Items[0].Owner)
	assert.Equal(t, 48, second.Items[0].Count)
	assert.Equal(t, "Warp Records", second.Items[2].Owner)

	past, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 9, Limit: 3, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 7, past.Total)

	_, err = src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 3, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	require.Len(t, yt.Runs(t), 1, "every page reads one listing")

	src.library.Forget()

	_, err = src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 3, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)

	runs := yt.Runs(t)
	require.Len(t, runs, 2, "a forgotten listing is read again")
	assertCookies(t, runs[0], testCookies)
	assert.Equal(t, links.Home+"/feed/playlists", runs[0][len(runs[0])-1])

	_, err = src.Playlists(ctx, catalog.PlaylistQuery{Offset: -1, Limit: 3, Sort: catalog.PlaylistSourceOrder})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)

	_, err = src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: catalog.PlaylistSourceOrder})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
}

// TestCookieFeedPlaylists covers the videos of Watch later and History.
//
// yt-dlp reads them with the account's cookies from YouTube's Watch later playlist and its history
// page. They hold the playable videos and Shorts in the order YouTube lists them, without a private
// placeholder. History's art comes from its first video.
func TestCookieFeedPlaylists(t *testing.T) {
	t.Parallel()

	server := youtubetest.NewMedia(t, pixel(t))
	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "feed/history", Cat: fixturePath(t, "history.json")},
		ytdlptest.Rule{Match: "list=WL", Cat: fixturePath(t, "watch-later.json")},
	)
	src := newCookieSource(t, yt, server)
	ctx := t.Context()

	later, err := src.PlaylistTracks(ctx, links.WatchLater)
	require.NoError(t, err)
	assert.Equal(t, []string{"Hw7-lights0", "dQw4w9WgXcQ"}, trackRefs(later), "the private placeholder is left out")

	watched, err := src.PlaylistTracks(ctx, links.History)
	require.NoError(t, err)
	require.Equal(t, []string{"nTR4o5Qy9dk", "sh0rtClip01", "Hw7-lights0"}, trackRefs(watched))
	assert.Equal(t, catalog.Track{
		Source: testKey, Ref: "nTR4o5Qy9dk", Title: "Night Drive (Official Video)", Artist: "The Coastals",
		Album: "", AlbumRef: "nTR4o5Qy9dk", Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: 0,
		Disc: 0, Number: 0, Duration: 213 * time.Second,
	}, watched[0])
	assert.Equal(t, "Synth riff in 30 seconds", watched[1].Title)
	assert.Empty(t, watched[1].Artist, "a Short in the history names no channel")
	assert.Equal(t, "Midnight Motel", watched[2].Artist, "the artist's channel is named without - Topic")

	fresh := newCookieSource(t, yt, server)

	body, _, err := fresh.Art(ctx, links.History)
	require.NoError(t, err)
	require.NoError(t, body.Close())
	assert.Equal(t, []string{"/vi/nTR4o5Qy9dk/hqdefault.jpg"}, server.RequestPaths())

	runs := yt.Runs(t)
	require.Len(t, runs, 3)
	assert.Equal(t, links.Home+"/playlist?list=WL", runs[0][len(runs[0])-1])
	assert.Equal(t, links.Home+"/feed/history", runs[1][len(runs[1])-1])
	assert.Equal(t, []string{"--playlist-end", "1", "--", links.Home + "/feed/history"}, runs[2][len(runs[2])-4:])

	for _, run := range runs {
		assertCookies(t, run, testCookies)
	}
}

// TestAccountTitle covers the names of the playlists YouTube keeps for every signed-in account, and
// a ref of any other playlist, which names itself.
func TestAccountTitle(t *testing.T) {
	t.Parallel()

	// tests pairs each ref with its title.
	tests := []struct {
		// ref is the playlist's ref.
		ref string
		// want is its title.
		want string
	}{
		{ref: links.LikedMusic, want: "Liked Music"},
		{ref: links.LikedVideos, want: "Liked Videos"},
		{ref: links.WatchLater, want: "Watch later"},
		{ref: links.History, want: "History"},
		{ref: "PLfakeOther", want: "PLfakeOther"},
	}

	for _, test := range tests {
		t.Run(test.ref, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, accountTitle(test.ref))
		})
	}
}

// googleAccount returns a Google account whose source is keyed youtube:1.
//
// Returns:
//   - accounts.Account: the account, whose recorded channel name is stale.
func googleAccount() accounts.Account {
	return accounts.Account{
		ID: 1, Kind: accounts.KindYouTube, Name: "yt", URL: links.Home, User: "old name",
		Extra: map[string]string{"mode": "google"}, Fields: slices.Clone(youtubelogin.GoogleFields()),
	}
}

// googleStore returns an in-memory secrets store that holds the fake's client and refresh token
// for acct.
//
// Parameters:
//   - t: the test.
//   - acct: the account.
//
// Returns:
//   - *secretstest.Memory: the store.
func googleStore(t *testing.T, acct *accounts.Account) *secretstest.Memory {
	t.Helper()

	creds := secretstest.NewMemory()

	for field, value := range map[string]string{
		signin.FieldClientID: googletest.ClientID, signin.FieldClientSecret: googletest.ClientSecret,
		signin.FieldRefreshToken: googletest.RefreshToken,
	} {
		require.NoError(t, creds.Set(t.Context(), map[string]secrets.Secret{secrets.Item(acct.ID, field): secrets.New(value)}))
	}

	return creds
}

// newGoogleSource returns the source of a Google account keyed youtube:1. The source runs the
// fake yt-dlp and reaches the fake Google.
//
// Parameters:
//   - t: the test.
//   - yt: the fake yt-dlp.
//   - api: the fake Google.
//
// Returns:
//   - *service: the source.
func newGoogleSource(t *testing.T, yt *ytdlptest.Fake, api *googletest.Fake) *service {
	t.Helper()

	acct := googleAccount()

	src, err := connect(t.Context(), googleStore(t, &acct), &acct, yt.Runner(), api.Client(), Endpoints{})
	require.NoError(t, err)

	return src
}

// TestGooglePlaylists covers a Google account's playlists through the Data API.
//
// Liked Music and Liked Videos come first and then the playlists the user made. A call reads 50 and
// gives the full count. The listing leaves out Watch later and History, since the Data API cannot
// fill them. The later pages read the first page's listing, without yt-dlp.
func TestGooglePlaylists(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 120, Items: 3})
	yt := ytdlptest.New(t)
	src := newGoogleSource(t, yt, api)
	ctx := t.Context()

	first, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Equal(t, 122, first.Total)
	require.Len(t, first.Items, 50)
	assert.Equal(t, catalog.Playlist{
		Source: testKey, Ref: links.LikedMusic, Title: "Liked Music", Owner: "nick", Count: 3, Duration: 0,
		Smart: false, ReadOnly: false,
	}, first.Items[0])
	assert.Equal(t, "Liked Videos", first.Items[1].Title)
	assert.Equal(t, googletest.PlaylistID(0), first.Items[2].Ref)

	calls := len(api.Calls())

	rest, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 50, Limit: 100, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Len(t, rest.Items, 72)
	assert.Equal(t, googletest.PlaylistID(119), rest.Items[71].Ref)
	assert.NotContains(t, refsOf(first.Items), links.WatchLater, "the Data API leaves Watch later empty")
	assert.NotContains(t, refsOf(first.Items), links.History, "the Data API has no history")
	assert.Len(t, api.Calls(), calls, "the later pages read the first page's listing")
	assert.Equal(t, []string{
		"POST /token", "GET /youtube/v3/channels", "GET /youtube/v3/playlists", "GET /youtube/v3/playlists",
		"GET /youtube/v3/playlists", "GET /youtube/v3/playlists",
	}, api.Calls(), "the channel, the liked playlists by ID, then three pages")
	assert.Empty(t, yt.Runs(t))

	summary, err := src.checkLists(ctx)
	require.NoError(t, err)
	assert.Equal(t, ", Google account · nick, 122 playlists", summary, "the listing read the channel's name")

	api.Change(func(opts *googletest.Options) { opts.NoLikedMusic = true })
	src.library.Forget()

	again, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 2, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Equal(t, 121, again.Total, "LM shows only when the API has it")
	assert.Equal(t, []string{links.LikedVideos, googletest.PlaylistID(0)}, refsOf(again.Items))
}

// TestGoogleTracks covers a Google account's videos. Its own and liked playlists read through the
// Data API, without private videos and with their lengths. Any other playlist, and the search, go
// through yt-dlp as an anonymous viewer.
func TestGoogleTracks(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2, Items: 60})
	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		ytdlptest.Rule{Match: "search_query", Cat: fixturePath(t, "playlist-search.json")},
		ytdlptest.Rule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")},
	)
	src := newGoogleSource(t, yt, api)
	ctx := t.Context()

	liked, err := src.PlaylistTracks(ctx, links.LikedMusic)
	require.NoError(t, err)
	require.Len(t, liked, 59, "the private video is left out")
	assert.Equal(t, catalog.Track{
		Source: testKey, Ref: googletest.VideoID(999, 1), Title: "Video 999-1", Artist: "Artist 999",
		AlbumRef: googletest.VideoID(999, 1), Duration: 3*time.Minute + 5*time.Second,
	}, liked[0])

	_, err = src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)

	own, err := src.PlaylistTracks(ctx, googletest.PlaylistID(1))
	require.NoError(t, err)
	assert.Len(t, own, 59)
	assert.Empty(t, yt.Runs(t), "the account's playlists come from the Data API")

	public, err := src.AlbumTracks(ctx, "PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)
	assert.Len(t, public, 2)

	_, err = src.Search(ctx, "night drive", catalog.KindAll, 5)
	require.NoError(t, err)

	runs := yt.Runs(t)
	require.Len(t, runs, 3)

	for _, run := range runs {
		assert.NotContains(t, run, "--cookies-from-browser")
		assert.NotContains(t, strings.Join(run, " "), googletest.RefreshToken)
	}
}

// TestGoogleSignedOut covers a sign-in Google no longer accepts, such as a refresh token of a
// client in the Testing state after seven days.
//
// The listing, a playlist's videos, and the source test all match the sign-in status every source
// shares. A project without the Data API enabled does not.
func TestGoogleSignedOut(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Revoked: true})
	yt := ytdlptest.New(t, workingRules(t)...)
	src := newGoogleSource(t, yt, api)
	ctx := t.Context()

	_, err := src.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistSourceOrder})
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorIs(t, err, google.ErrSignedOut)

	_, err = src.PlaylistTracks(ctx, links.LikedVideos)
	require.ErrorIs(t, err, source.ErrSignIn)

	_, err = src.verify(ctx)
	require.ErrorIs(t, err, source.ErrSignIn)

	disabled := googletest.New(t, &googletest.Options{Channel: "nick", Disabled: true})

	_, err = newGoogleSource(t, yt, disabled).Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistSourceOrder})
	require.ErrorIs(t, err, signin.ErrAPIDisabled)
	require.ErrorContains(t, err, "the YouTube Data API v3 is not enabled in the Google Cloud project")
	require.NotErrorIs(t, err, source.ErrSignIn)
}

// TestGoogleCheck covers the source test of a Google account. It gives yt-dlp's version, the account with
// its channel's name now, and how many playlists it lists.
func TestGoogleCheck(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 12})
	yt := ytdlptest.New(t, workingRules(t)...)

	found, err := newGoogleSource(t, yt, api).verify(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "only through yt-dlp 2026.08.19, Google account · nick, 14 playlists", found.summary("2026.08.19"))
	assert.False(t, slices.ContainsFunc(yt.Runs(t), func(run []string) bool { return slices.Contains(run, "--version") }),
		"only the summary needs the version, and the caller gives it")

	empty := googletest.New(t, &googletest.Options{})

	found, err = newGoogleSource(t, yt, empty).verify(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "only through yt-dlp 2026.08.19, Google account, 1 playlist", found.summary("2026.08.19"),
		"an account without a channel has no likes, and LM is what the API gives")
}

// TestGoogleGoneVideos covers a video a playlist lists under its title that videos.list leaves out.
// It stays in the playlist and is marked unavailable, while the others are not.
func TestGoogleGoneVideos(t *testing.T) {
	t.Parallel()

	gone := googletest.VideoID(1, 3)
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2, Items: 5, Gone: []string{gone}})
	src := newGoogleSource(t, ytdlptest.New(t), api)

	_, err := src.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)

	tracks, err := src.PlaylistTracks(t.Context(), googletest.PlaylistID(1))
	require.NoError(t, err)
	require.Len(t, tracks, 4, "only the private title is left out")

	for i := range tracks {
		assert.Equal(t, tracks[i].Ref == gone, src.resolver.Unavailable(tracks[i].Ref), tracks[i].Ref)
	}
}
