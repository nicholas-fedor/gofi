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
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// TestSearchVideos covers a search for videos. It leaves out what is no video, reads the next page
// when the first has too few, and marks the videos that have not started or need an account.
func TestSearchVideos(t *testing.T) {
	t.Parallel()

	pages := map[string]json.RawMessage{
		"": fixture(t, "search.json"), "fake-page-2": fixture(t, "search-next.json"),
	}

	client, api := newTestClient(t, func(asked *youtubetest.Request) any { return pages[asked.Continuation] })

	found, err := client.SearchVideos(t.Context(), "night drive", 10)
	require.NoError(t, err)

	type shown struct {
		title, channel   string
		length           time.Duration
		upcoming, locked bool
	}

	all := make([]shown, 0, len(found))
	for _, one := range found {
		all = append(all, shown{one.Title, one.Channel, one.Duration, one.Upcoming, one.Locked})
	}

	assert.Equal(t, []shown{
		{"Night Drive (Official Video)", "The Coastals", 3*time.Minute + 33*time.Second, false, false},
		{"Night Drive 10 Hours", "The Coastals and Harbor Lights", 10*time.Hour + 3*time.Second, false, false},
		{"Night Drive Radio", "Harbor Lights", 0, false, false},
		{"Night Drive (Premiere)", "The Coastals", 0, true, false},
		{"Night Drive (Members)", "The Coastals", 4*time.Minute + 5*time.Second, false, true},
		{"Night Drive (Film)", "Harbor Films", 91 * time.Minute, false, true},
		{"Night Drive (Live)", "The Coastals", 5*time.Minute + 24*time.Second, false, false},
	}, all)

	assert.Equal(t, testVideo, found[0].ID)
	assert.Equal(t, []Thumbnail{
		{URL: "https://i.ytimg.com/vi/fakeVideo01/hq720.jpg", Width: 360, Height: 202},
		{URL: "https://i.ytimg.com/vi/fakeVideo01/hq720.jpg", Width: 720, Height: 405},
	}, found[0].Thumbnails)

	asked := api.Requests()
	require.Len(t, asked, 2)
	assert.Equal(t, "night drive", asked[0].Query)
	assert.Equal(t, onlyVideos, asked[0].Params)
	assert.Empty(t, asked[1].Query, "a later page is asked for by its token alone")

	found, err = client.SearchVideos(t.Context(), "night drive", 2)
	require.NoError(t, err)
	assert.Len(t, found, 2)
	assert.Len(t, api.Requests(), 3, "one page has enough")
}

// TestSearchPlaylists covers a search for playlists. A mix has no count, and a video is left out.
func TestSearchPlaylists(t *testing.T) {
	t.Parallel()

	client, api := newTestClient(t, func(*youtubetest.Request) any { return fixture(t, "playlists.json") })

	found, err := client.SearchPlaylists(t.Context(), "night drive", 10)
	require.NoError(t, err)
	require.Len(t, found, 2)

	assert.Equal(t, "PLfakeFakeFakeFake01", found[0].ID)
	assert.Equal(t, "Night Drive Mix", found[0].Title)
	assert.Equal(t, "The Coastals", found[0].Owner)
	assert.Equal(t, 1204, found[0].Count)
	assert.Len(t, found[0].Thumbnails, 2)
	assert.Zero(t, found[1].Count)

	assert.Equal(t, links.PlaylistFilter, api.Requests()[0].Params)
}

// TestSearchNoResults covers a search that YouTube says has no matches. Its answer has a notice in place
// of the results.
func TestSearchNoResults(t *testing.T) {
	t.Parallel()

	client, _ := newTestClient(t, func(*youtubetest.Request) any {
		answer := youtubetest.SearchPage(map[string]any{"backgroundPromoRenderer": map[string]any{}})
		answer["estimatedResults"] = "0"

		return answer
	})

	videos, err := client.SearchVideos(t.Context(), "night drive", 10)
	require.NoError(t, err)
	assert.Empty(t, videos)

	playlists, err := client.SearchPlaylists(t.Context(), "night drive", 10)
	require.NoError(t, err)
	assert.Empty(t, playlists)
}

// TestSearchUnreadable covers an answer in which gofi finds nothing. It is an error, since YouTube may
// have changed what it sends.
func TestSearchUnreadable(t *testing.T) {
	t.Parallel()

	client, _ := newTestClient(t, func(*youtubetest.Request) any { return map[string]any{"contents": map[string]any{}} })

	_, err := client.SearchVideos(t.Context(), "night drive", 10)
	require.ErrorIs(t, err, errUnreadable)

	_, err = client.SearchPlaylists(t.Context(), "night drive", 10)
	require.ErrorIs(t, err, errUnreadable)
}
