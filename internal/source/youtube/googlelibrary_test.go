// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/signin"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
)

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
//   - *Source: the source.
func newGoogleSource(t *testing.T, yt *ytdlptest.Fake, api *googletest.Fake) *Source {
	t.Helper()

	acct := googleAccount()

	src, err := Connect(t.Context(), googleStore(t, &acct), &acct, yt.Runner(), api.Client(), Endpoints{})
	require.NoError(t, err)

	return src
}

// TestGooglePlaylists covers a Google account's playlists through the Data API. Liked Music and
// Liked Videos come first, then the playlists the user made, 50 to a call, with the full count.
// Neither Watch later nor History is listed, since the Data API cannot fill them. The later
// pages read the first page's listing, and no run of yt-dlp lists them.
func TestGooglePlaylists(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 120, Items: 3})
	yt := ytdlptest.New(t)
	src := newGoogleSource(t, yt, api)
	ctx := t.Context()

	first, err := src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, 122, first.Total)
	require.Len(t, first.Items, 50)
	assert.Equal(t, catalog.Playlist{
		Source: testKey, Ref: links.LikedMusic, Title: "Liked Music", Owner: "nick", Count: 3, Duration: 0,
	}, first.Items[0])
	assert.Equal(t, "Liked Videos", first.Items[1].Title)
	assert.Equal(t, googletest.PlaylistID(0), first.Items[2].Ref)

	calls := len(api.Calls())

	rest, err := src.Playlists(ctx, catalog.ListQuery{Offset: 50, Limit: 100})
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

	login := src.Login()
	assert.Equal(t, "Google account · nick", login.Summary(), "the listing read the channel's name")

	api.Change(func(opts *googletest.Options) { opts.NoLikedMusic = true })

	again, err := src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, 121, again.Total, "LM shows only when the API has it")
	assert.Equal(t, []string{links.LikedVideos, googletest.PlaylistID(0)}, refsOf(again.Items))
}

// TestGoogleTracks covers a Google account's videos. Its own and liked playlists read through
// the Data API, without private videos and with their lengths. Any other playlist, and the
// search, go through yt-dlp as an anonymous viewer.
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

	_, err = src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 10})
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
// client in the Testing state after seven days. The listing, a playlist's videos and the source
// test all match the sign-in status every source shares. A project without the Data API enabled
// does not.
func TestGoogleSignedOut(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Revoked: true})
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})
	src := newGoogleSource(t, yt, api)
	ctx := t.Context()

	_, err := src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorIs(t, err, google.ErrSignedOut)

	_, err = src.PlaylistTracks(ctx, links.LikedVideos)
	require.ErrorIs(t, err, source.ErrSignIn)

	_, err = src.Describe(ctx)
	require.ErrorIs(t, err, source.ErrSignIn)

	disabled := googletest.New(t, &googletest.Options{Channel: "nick", Disabled: true})

	_, err = newGoogleSource(t, yt, disabled).Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, google.ErrAPIDisabled)
	require.NotErrorIs(t, err, source.ErrSignIn)
}

// TestGoogleDescribe covers the source test of a Google account: yt-dlp's version, the account
// with its channel's name now, and how many playlists it lists.
func TestGoogleDescribe(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 12})
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})

	described, err := newGoogleSource(t, yt, api).Describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19, Google account · nick, 14 playlists", described)

	empty := googletest.New(t, &googletest.Options{})

	described, err = newGoogleSource(t, yt, empty).Describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19, Google account, 1 playlist", described,
		"an account without a channel has no likes, and LM is what the API gives")
}

// TestGoogleGoneVideos covers a video a playlist lists under its title that videos.list leaves
// out, as it does one deleted or made private. It stays in the playlist and is marked
// unavailable, while the others are not.
func TestGoogleGoneVideos(t *testing.T) {
	t.Parallel()

	gone := googletest.VideoID(1, 3)
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2, Items: 5, Gone: []string{gone}})
	src := newGoogleSource(t, ytdlptest.New(t), api)

	_, err := src.Playlists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)

	tracks, err := src.PlaylistTracks(t.Context(), googletest.PlaylistID(1))
	require.NoError(t, err)
	require.Len(t, tracks, 4, "only the private title is left out")

	for i := range tracks {
		assert.Equal(t, tracks[i].Ref == gone, src.resolver.Unavailable(tracks[i].Ref), tracks[i].Ref)
	}
}
