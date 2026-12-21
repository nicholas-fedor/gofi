// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package links

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseLink covers each kind of link gofi plays, with the page yt-dlp reads it from, and the
// links it refuses: other sites, bad IDs, and pages that name nothing to play.
func TestParseLink(t *testing.T) {
	t.Parallel()

	// cases lists a link with what it names and its page, or that it is refused.
	cases := []struct {
		name string
		raw  string
		want Target
		page string
	}{
		{
			name: "watch", raw: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=42",
			want: Target{Video: "dQw4w9WgXcQ", Playlist: "", music: false},
			page: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		},
		{
			name: "short link", raw: " https://youtu.be/dQw4w9WgXcQ?si=share ",
			want: Target{Video: "dQw4w9WgXcQ", Playlist: "", music: false},
			page: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		},
		{
			name: "mobile shorts", raw: "https://m.youtube.com/shorts/sh0rtVid-01",
			want: Target{Video: "sh0rtVid-01", Playlist: "", music: false},
			page: "https://www.youtube.com/watch?v=sh0rtVid-01",
		},
		{
			name: "music", raw: "https://music.youtube.com/watch?v=Xb1-3_zQ0aA&feature=share",
			want: Target{Video: "Xb1-3_zQ0aA", Playlist: "", music: true},
			page: "https://music.youtube.com/watch?v=Xb1-3_zQ0aA",
		},
		{
			name: "playlist", raw: "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001",
			want: Target{Video: "", Playlist: "PLfakeNightDriveMix0000000000000001", music: false},
			page: "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001",
		},
		{
			name: "mix", raw: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=RDdQw4w9WgXcQ&start_radio=1",
			want: Target{Video: "dQw4w9WgXcQ", Playlist: "RDdQw4w9WgXcQ", music: false},
			page: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=RDdQw4w9WgXcQ",
		},
		{
			name: "music album", raw: "https://music.youtube.com/browse/MPREb_fakeAlbum01",
			want: Target{Video: "", Playlist: "MPREb_fakeAlbum01", music: true},
			page: "https://music.youtube.com/browse/MPREb_fakeAlbum01",
		},
		{name: "other site", raw: "https://example.com/watch?v=dQw4w9WgXcQ"},
		{name: "look-alike host", raw: "https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ"},
		{name: "bad video ID", raw: "https://youtu.be/not-an-id"},
		{name: "channel", raw: "https://www.youtube.com/@thecoastals"},
		{name: "not a link", raw: "night drive"},
		{name: "file link", raw: "file:///etc/passwd"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			found, err := Parse(tc.raw)
			if tc.page == "" {
				require.ErrorIs(t, err, errNotYouTube)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, found)
			assert.Equal(t, tc.page, found.Page())
		})
	}
}

// TestPages covers the pages of refs: a video's watch page, a playlist's page, History's page,
// and the refs that are neither. It also covers the playlist search page of a query.
func TestPages(t *testing.T) {
	t.Parallel()

	page, err := VideoPage("dQw4w9WgXcQ")
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/watch?v=dQw4w9WgXcQ", page)

	_, err = VideoPage("--exec=rm")
	require.ErrorIs(t, err, errBadRef)

	page, err = PlaylistPage("PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001", page)

	page, err = PlaylistPage(History)
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/feed/history", page, "History is a page of its own, not a playlist")

	page, err = PlaylistPage(WatchLater)
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/playlist?list=WL", page)

	_, err = PlaylistPage("dQw4w9WgXcQ")
	require.ErrorIs(t, err, errBadRef, "a video ID is no playlist")

	_, err = PlaylistPage("PL with spaces")
	require.ErrorIs(t, err, errBadRef)

	assert.Equal(t, "https://www.youtube.com/results?search_query=night+drive%26sp&sp=EgIQAw%3D%3D",
		PlaylistSearchPage("night drive&sp"), "the query is escaped, so it adds no filter")
}

// TestCleanQuery covers readying a query: control characters become spaces, space is trimmed, and a
// long query is cut.
func TestCleanQuery(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "night drive", CleanQuery(" night\ndrive \x00"))
	assert.Empty(t, CleanQuery(" \t\n"))
	assert.Len(t, []rune(CleanQuery(strings.Repeat("ü", queryLimit+5))), queryLimit)
}

// TestIsLink covers telling a link from a file path.
func TestIsLink(t *testing.T) {
	t.Parallel()

	assert.True(t, IsLink("https://youtu.be/dQw4w9WgXcQ"))
	assert.True(t, IsLink(" HTTP://example.com"))
	assert.False(t, IsLink("/music/night-drive.mp3"))
	assert.False(t, IsLink("youtu.be/dQw4w9WgXcQ"))
}
