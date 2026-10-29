// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseLink covers each kind of link gofi plays, with the page yt-dlp reads it from, and the
// links it refuses: other sites, bad IDs and pages that name nothing to play.
func TestParseLink(t *testing.T) {
	t.Parallel()

	// cases lists a link with what it names and its page, or that it is refused.
	cases := []struct {
		name string
		raw  string
		want target
		page string
	}{
		{
			name: "watch", raw: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=42",
			want: target{video: "dQw4w9WgXcQ", playlist: "", music: false},
			page: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		},
		{
			name: "short link", raw: " https://youtu.be/dQw4w9WgXcQ?si=share ",
			want: target{video: "dQw4w9WgXcQ", playlist: "", music: false},
			page: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		},
		{
			name: "mobile shorts", raw: "https://m.youtube.com/shorts/sh0rtVid-01",
			want: target{video: "sh0rtVid-01", playlist: "", music: false},
			page: "https://www.youtube.com/watch?v=sh0rtVid-01",
		},
		{
			name: "music", raw: "https://music.youtube.com/watch?v=Xb1-3_zQ0aA&feature=share",
			want: target{video: "Xb1-3_zQ0aA", playlist: "", music: true},
			page: "https://music.youtube.com/watch?v=Xb1-3_zQ0aA",
		},
		{
			name: "playlist", raw: "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001",
			want: target{video: "", playlist: "PLfakeNightDriveMix0000000000000001", music: false},
			page: "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001",
		},
		{
			name: "mix", raw: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=RDdQw4w9WgXcQ&start_radio=1",
			want: target{video: "dQw4w9WgXcQ", playlist: "RDdQw4w9WgXcQ", music: false},
			page: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=RDdQw4w9WgXcQ",
		},
		{
			name: "music album", raw: "https://music.youtube.com/browse/MPREb_fakeAlbum01",
			want: target{video: "", playlist: "MPREb_fakeAlbum01", music: true},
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

			found, err := parseLink(tc.raw)
			if tc.page == "" {
				require.ErrorIs(t, err, ErrNotYouTube)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, found)
			assert.Equal(t, tc.page, found.page())
		})
	}
}

// TestPages covers the pages of refs: a video's watch page, a playlist's page, History's page,
// and the refs that are neither.
func TestPages(t *testing.T) {
	t.Parallel()

	page, err := videoPage("dQw4w9WgXcQ")
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/watch?v=dQw4w9WgXcQ", page)

	_, err = videoPage("--exec=rm")
	require.ErrorIs(t, err, ErrBadRef)

	page, err = playlistPage("PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001", page)

	page, err = playlistPage(History)
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/feed/history", page, "History is a page of its own, not a playlist")

	page, err = playlistPage(WatchLater)
	require.NoError(t, err)
	assert.Equal(t, "https://www.youtube.com/playlist?list=WL", page)

	_, err = playlistPage("dQw4w9WgXcQ")
	require.ErrorIs(t, err, ErrBadRef, "a video ID is no playlist")

	_, err = playlistPage("PL with spaces")
	require.ErrorIs(t, err, ErrBadRef)
}

// TestCleanQuery covers readying a query. Control characters become spaces and space is
// trimmed. A long query is cut.
func TestCleanQuery(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "night drive", cleanQuery(" night\ndrive \x00"))
	assert.Empty(t, cleanQuery(" \t\n"))
	assert.Len(t, []rune(cleanQuery(strings.Repeat("ü", queryLimit+5))), queryLimit)
}

// TestIsLink covers telling a link from a file path.
func TestIsLink(t *testing.T) {
	t.Parallel()

	assert.True(t, IsLink("https://youtu.be/dQw4w9WgXcQ"))
	assert.True(t, IsLink(" HTTP://example.com"))
	assert.False(t, IsLink("/music/night-drive.mp3"))
	assert.False(t, IsLink("youtu.be/dQw4w9WgXcQ"))
}
