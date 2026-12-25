// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
)

// titles returns the titles of videos.
//
// Parameters:
//   - videos: the videos.
//
// Returns:
//   - []string: the titles, in order.
func titles(videos []Video) []string {
	found := make([]string, 0, len(videos))
	for i := range videos {
		found = append(found, videos[i].Title)
	}

	return found
}

// TestPlaylist covers a playlist of two pages. The next page is the one the list of videos leads to,
// and never the playlists YouTube recommends below it.
func TestPlaylist(t *testing.T) {
	t.Parallel()

	pages := map[string]json.RawMessage{
		"": fixture(t, "playlist.json"), "fake-page-2": fixture(t, "playlist-next.json"),
	}

	client, api := newTestClient(t, func(asked *youtubetest.Request) any { return pages[asked.Continuation] })

	found, err := client.Playlist(t.Context(), "PLfakeFakeFakeFake01", "", 1000)
	require.NoError(t, err)

	assert.Equal(t, []string{
		"Night Drive (Official Video)", "Night Drive (Members)", "Night Drive (Premiere)", "Night Drive (Live)",
	}, titles(found.Videos))
	assert.Equal(t, 3*time.Minute+33*time.Second, found.Videos[0].Duration)
	assert.Equal(t, "The Coastals", found.Videos[0].Channel)
	assert.Len(t, found.Videos[0].Thumbnails, 2)
	assert.True(t, found.Videos[1].Locked)
	assert.True(t, found.Videos[2].Upcoming)
	assert.Equal(t, []Thumbnail{{URL: "https://i.ytimg.com/vi/fakeVideo01/hq720.jpg", Width: 480, Height: 270}},
		found.Thumbnails)

	asked := api.Requests()
	require.Len(t, asked, 2)
	assert.Equal(t, "VLPLfakeFakeFakeFake01", asked[0].BrowseID)
	assert.Empty(t, asked[1].BrowseID)
}

// TestPlaylistAlbum covers a YouTube Music album, whose page names the playlist with its songs.
func TestPlaylistAlbum(t *testing.T) {
	t.Parallel()

	const page = "MPREb_fakeFake01"

	client, api := newTestClient(t, func(asked *youtubetest.Request) any {
		if asked.BrowseID == page {
			return fixture(t, "album.json")
		}

		return youtubetest.PlaylistPage(youtubetest.Video{ID: testVideo, Title: "Night Drive", Clock: "3:33"})
	})

	found, err := client.Playlist(t.Context(), page, "", 1000)
	require.NoError(t, err)
	assert.Equal(t, []string{"Night Drive"}, titles(found.Videos))

	asked := api.Requests()
	require.Len(t, asked, 2)
	assert.Equal(t, "WEB_REMIX", asked[0].Context.Client.Name)
	assert.Equal(t, "VLOLAK5uy_fakeFakeFakeFakeFake01", asked[1].BrowseID)
}

// TestPlaylistAlbumUnreadable covers an album page without the ID of a playlist.
func TestPlaylistAlbumUnreadable(t *testing.T) {
	t.Parallel()

	for name, address := range map[string]string{
		"no address": "", "no list": "https://music.youtube.com/playlist", "bad address": "https://%zz/",
		"bad list": "https://music.youtube.com/playlist?list=a+b",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, api := newTestClient(t, func(*youtubetest.Request) any {
				return map[string]any{"microformat": map[string]any{
					"microformatDataRenderer": map[string]any{"urlCanonical": address},
				}}
			})

			_, err := client.Playlist(t.Context(), "MPREb_fakeFake01", "", 1000)
			require.ErrorIs(t, err, errUnreadable)
			assert.Len(t, api.Requests(), 1)
		})
	}
}

// TestPlaylistMix covers a mix. Each page starts from the last video of the one before and repeats some
// of its videos, which the mix lists once. A page without a new video ends it.
func TestPlaylistMix(t *testing.T) {
	t.Parallel()

	client, api := newTestClient(t, func(asked *youtubetest.Request) any {
		if asked.VideoID == testVideo {
			return fixture(t, "mix.json")
		}

		return fixture(t, "mix-next.json")
	})

	found, err := client.Playlist(t.Context(), "RDfakeVideo01", testVideo, 1000)
	require.NoError(t, err)
	assert.Equal(t, []string{"Night Drive (Official Video)", "Night Drive 10 Hours", "Night Drive (Live)"},
		titles(found.Videos))
	assert.Empty(t, found.Thumbnails)

	asked := api.Requests()
	require.Len(t, asked, 3)

	for i, from := range []string{testVideo, "fakeVideo02", "fakeVideo07"} {
		assert.Equal(t, youtubetest.EndpointNext, asked[i].Endpoint)
		assert.Equal(t, from, asked[i].VideoID)
		assert.Equal(t, "RDfakeVideo01", asked[i].PlaylistID)
	}
}

// TestPlaylistMixLimit covers a mix that never ends, which stops at 50 videos.
func TestPlaylistMixLimit(t *testing.T) {
	t.Parallel()

	at := 0

	client, _ := newTestClient(t, func(*youtubetest.Request) any {
		page := make([]youtubetest.Video, 0, 20)

		for range 20 {
			at++

			page = append(page, youtubetest.Video{ID: "fakeVideo" + string(rune('A'+at)), Title: "Night Drive"})
		}

		return youtubetest.MixPage(page...)
	})

	found, err := client.Playlist(t.Context(), "RDfakeVideo01", "", 1000)
	require.NoError(t, err)
	assert.Len(t, found.Videos, 50)
}

// TestPlaylistCurated covers a playlist YouTube Music keeps, which has a page although its ID starts as
// a mix's does.
func TestPlaylistCurated(t *testing.T) {
	t.Parallel()

	client, api := newTestClient(t, func(*youtubetest.Request) any { return fixture(t, "playlist-next.json") })

	_, err := client.Playlist(t.Context(), "RDCLAK5uy_fake", "", 1000)
	require.NoError(t, err)
	assert.Equal(t, "VLRDCLAK5uy_fake", api.Requests()[0].BrowseID)
}

// TestPlaylistRefused covers a playlist that YouTube does not show. gofi says so for a reason it knows and for
// an album that does not exist, whose page has none. Any other page without videos is one gofi cannot read.
func TestPlaylistRefused(t *testing.T) {
	t.Parallel()

	const (
		playlist = "PLfakeFakeFakeFake01"
		album    = "MPREb_fakeFake01"
	)

	notice := youtubetest.AlertPage("INFO", "Unavailable videos are hidden")

	// tests are what is asked for and YouTube's answer, with the failure and what it says.
	for name, tt := range map[string]struct {
		answer any
		want   error
		id     string
		says   string
	}{
		"private": {id: playlist, answer: fixture(t, "private.json"), want: refusal.ErrUnavailable, says: "does not exist"},
		"another reason": {
			id: playlist, answer: youtubetest.AlertPage("ERROR", "Unknown error."), want: errUnreadable, says: "Unknown error.",
		},
		"a notice":   {id: playlist, answer: notice, want: errUnreadable},
		"gone album": {id: album, answer: fixture(t, "album-gone.json"), want: refusal.ErrUnavailable, says: "album"},
		"mix":        {id: "RDfakeVideo01", answer: youtubetest.MixPage(), want: errUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, api := newTestClient(t, func(*youtubetest.Request) any { return tt.answer })

			_, err := client.Playlist(t.Context(), tt.id, "", 1000)
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, tt.says)
			assert.Len(t, api.Requests(), 1)
		})
	}
}

// TestPlaylistRefusedPartway covers a later page that YouTube does not show. The playlist ends with the
// videos of the pages before it.
func TestPlaylistRefusedPartway(t *testing.T) {
	t.Parallel()

	client, api := newTestClient(t, func(asked *youtubetest.Request) any {
		if asked.Continuation == "" {
			return fixture(t, "playlist.json")
		}

		return fixture(t, "private.json")
	})

	found, err := client.Playlist(t.Context(), "PLfakeFakeFakeFake01", "", 1000)
	require.NoError(t, err)
	assert.NotEmpty(t, found.Videos)
	assert.Len(t, api.Requests(), 2)
}

// TestPlaylistFailures covers a request that fails partway, which fails the listing.
func TestPlaylistFailures(t *testing.T) {
	t.Parallel()

	partway, _ := newTestClient(t, func(asked *youtubetest.Request) any {
		if asked.Continuation == "" && asked.BrowseID == "VLPLfakeFakeFakeFake01" {
			return fixture(t, "playlist.json")
		}

		return nil
	})

	for _, playlist := range []string{"PLfakeFakeFakeFake01", "MPREb_fakeFake01", "RDfakeVideo01"} {
		_, err := partway.Playlist(t.Context(), playlist, "", 1000)
		require.Error(t, err, playlist)
	}
}
