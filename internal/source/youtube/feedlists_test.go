// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// TestCookiePlaylists covers the playlists of a cookie account. Liked Music, Liked Videos,
// Watch later and History come first, with the sizes the listing gives them. The rest follow
// once each in YouTube's order, whether the listing names one in its link alone or with the VL
// prefix of its browse page. Videos and entries that name no playlist are left out. Watch later,
// which the listing names, is not listed twice. The first page lists afresh and the later pages
// read the same listing.
func TestCookiePlaylists(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")})
	src := newCookieSource(t, yt, nil)
	ctx := t.Context()

	first, err := src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 4})
	require.NoError(t, err)
	assert.Equal(t, 7, first.Total)
	assert.Equal(t, []catalog.Playlist{
		{Source: testKey, Ref: links.LikedMusic, Title: "Liked Music", Owner: "", Count: 412, Duration: 0},
		{Source: testKey, Ref: links.LikedVideos, Title: "Liked Videos", Owner: "", Count: 1287, Duration: 0},
		{Source: testKey, Ref: links.WatchLater, Title: "Watch later", Owner: "", Count: 5, Duration: 0},
		{Source: testKey, Ref: links.History, Title: "History", Owner: "", Count: 0, Duration: 0},
	}, first.Items)

	second, err := src.Playlists(ctx, catalog.ListQuery{Offset: 4, Limit: 4})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"PLfakeLateNight00000000000000000001", "PLfakeKexp000000000000000000000002", "PLfakeWarp0000000000000000000000003",
	}, refsOf(second.Items))
	assert.Equal(t, "nick", second.Items[0].Owner)
	assert.Equal(t, 48, second.Items[0].Count)
	assert.Equal(t, "Warp Records", second.Items[2].Owner)

	past, err := src.Playlists(ctx, catalog.ListQuery{Offset: 9, Limit: 3})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 7, past.Total)

	require.Len(t, yt.Runs(t), 1, "the later pages read the first page's listing")

	_, err = src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 3})
	require.NoError(t, err)

	runs := yt.Runs(t)
	require.Len(t, runs, 2, "the first page lists afresh")
	assertCookies(t, runs[0], testCookies)
	assert.Equal(t, links.Home+"/feed/playlists", runs[0][len(runs[0])-1])

	_, err = src.Playlists(ctx, catalog.ListQuery{Offset: -1, Limit: 3})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)

	_, err = src.Playlists(ctx, catalog.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
}

// TestCookieFeedPlaylists covers the videos of Watch later and History. yt-dlp reads them with
// the account's cookies from YouTube's Watch later playlist and its history page. They hold the
// playable videos and Shorts in the order YouTube lists them, without a private placeholder.
// History's art comes from its first video.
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

// TestAccountTitle covers the names of the playlists YouTube keeps for every signed-in
// account, and a ref of any other playlist, which names itself.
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
