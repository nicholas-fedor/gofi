// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestPlaylistDetailInModel covers enter on a playlist, which opens its detail and loads its
// videos through PlaylistTracks, enter there, which plays the playlist from the video under the
// cursor, and esc, which goes back to the playlists.
func TestPlaylistDetailInModel(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistQueue(lister.videos, playback.Origin{Source: boardYouTubeKey, Ref: boardLikedRef})

	ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	require.NotNil(t, m.view.lists.shelf.detail)
	assert.Nil(t, m.view.shelf.detail, "the Albums tab's detail stays closed")
	assert.True(t, m.view.lists.shelf.detail.playlist)
	assert.Equal(t, []string{boardLikedRef}, lister.lists)
	assert.Empty(t, lister.refs, "the detail asks for the playlist's videos, not an album's tracks")

	rows := splitFrame(m)
	assert.Contains(t, rows[0], "gofi › Playlists › Liked Music")
	assert.Contains(t, plainFrame(m), "20 videos  ·  27 h 48 min")
	assert.Contains(t, plainFrame(m), "Channel")
	assert.Contains(t, plainFrame(m), "1–15 of 20")

	pressAndLoad(t, m, keyRune('j'))
	assert.Nil(t, press(t, m, keyCode(tea.KeyEnter)))

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.Nil(t, m.view.lists.shelf.detail)
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Playlists 3 ")

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Nil(t, m.view.lists.shelf.detail, "the Playlists key goes back to the list")
}

// TestServerPlaylistDetail covers a server's playlist: its count column reads Tracks, and its
// detail counts tracks and names their artists, where a YouTube playlist's counts videos and
// names their channels.
func TestServerPlaylistDetail(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	for i := range lister.playlists {
		lister.playlists[i].Source = designtest.ServerKey
	}

	for i := range lister.videos {
		lister.videos[i].Source = designtest.ServerKey
	}

	m, _ := playlistsModelWith(t, nil, playlistServer(designtest.ServerKey, boardServerName, lister))

	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Contains(t, splitFrame(m)[fullTop+1], "Tracks     Length")

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	frame := plainFrame(m)
	assert.Contains(t, frame, "20 tracks  ·  27 h 48 min")
	assert.Contains(t, frame, "Artist")
	assert.NotContains(t, frame, "Channel")
}

// TestPlaylistHelpers covers the row a playlist lands as, the queue items of its videos, which
// name it as their album, the playing marker those items give it, and the loads a source
// without playlists refuses.
func TestPlaylistHelpers(t *testing.T) {
	t.Parallel()

	playlist := sources.Playlist{
		Source: boardYouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31, Duration: hms(1, 58, 44),
	}

	row := playlistAlbum(&playlist)
	assert.Equal(t, sources.Album{
		Source: boardYouTubeKey, Ref: "PL1", Title: "Running", Artist: "nick", Tracks: 31, Duration: hms(1, 58, 44),
	}, row)

	videos := likedVideos()[:2]
	items := playlistQueue(videos, playlistOrigin(&row))
	require.Len(t, items, 2)
	assert.Equal(t, videos[1].Ref, items[1].Ref)
	assert.Equal(t, playback.Origin{Source: boardYouTubeKey, Ref: "PL1"}, items[1].From)
	assert.Equal(t, videos[1].AlbumRef, items[1].AlbumRef)
	assert.True(t, playsFromPlaylist(&items[0], &row))

	other := items[0]
	other.From.Source = "youtube:6"
	assert.False(t, playsFromPlaylist(&other, &row), "another account's playlist is not the one playing")
	assert.False(t, playsFromPlaylist(&playback.Item{}, &sources.Album{}), "nothing plays from no playlist")

	m, _ := playlistsModel(t, newFakePlaylists())
	files, _ := m.lineup.byKey(sources.LocalKey)
	assert.Nil(t, m.loadPlaylist(&files, "PL1", addAll), "the local files list no playlists")
	assert.Nil(t, m.fetchPlaylists([]int{0}), "the Playlists view lists no source before it opens")
	assert.Nil(t, m.foundPlaylist("gone:1", "PL1", addAll), "no source has the key")
	assert.Nil(t, m.choosePlaylists(sources.LocalKey), "the local files are no playlist source")
	assert.Nil(t, m.refreshPlaylists(), "nothing to refresh before the view opens")
}
