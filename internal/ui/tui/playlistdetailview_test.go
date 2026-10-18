// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// TestDrawPlaylistDetail covers a playlist's detail drawn as an album: its title and owner, its
// meta row, its videos with their channels, and the range of the videos that show in the bottom
// border.
func TestDrawPlaylistDetail(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	detail := likedMusicDetail(t)
	cv := canvas.New(96, 29, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}

	drawPlaylistDetail(cv, &area, detail, &playback.State{}, nil, &favoriteMarks{}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[0], detail.album.Title)
	assert.Contains(t, rows[3], detail.album.Artist)
	assert.Contains(t, rows[5], "412 videos  ·  27 h 48 min")
	assert.Contains(t, rows[11], "Channel")
	assert.Contains(t, rows[28], "1–15 of 412")
}

// TestPlaylistMeta covers the meta row of a playlist's detail and of Favorites.
func TestPlaylistMeta(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "412 videos  ·  27 h 48 min", playlistMeta(likedMusicDetail(t)))
	assert.Equal(t, builtinMeta(boardFavoritesDetail(t)), playlistMeta(boardFavoritesDetail(t)))
}

// TestPlaylistDetailZones covers the clicks on the playlist detail's zones on the Playlists view:
// a click selects a video, the wheel moves the cursor, a double-click plays from a video, the back
// hint asks to go back, and the zones are left alone on another view or with no detail open.
func TestPlaylistDetailZones(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	_, ok := m.playlistDetailClick(albumdetail.RowZone{Index: 1})
	assert.False(t, ok, "no detail shows on the Albums tab")

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.NotNil(t, m.view.lists.detail)

	cmd, ok := m.playlistDetailClick(albumdetail.RowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, m.view.lists.detail.list.Pos.Cursor)

	cmd, ok = m.playlistDetailScroll(albumdetail.RowZone{Index: 2}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 3, m.view.lists.detail.list.Pos.Cursor)

	ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	cmd, ok = m.playlistDetailDoubleClick(albumdetail.RowZone{Index: 1})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, ok = m.playlistDetailClick(albumdetail.BackZone{})
	require.True(t, ok)
	assert.Equal(t, albumdetail.BackMsg{}, cmd())

	_, ok = m.playlistDetailClick("other")
	assert.False(t, ok)

	_, ok = m.playlistDetailDoubleClick(albumdetail.AddZone{})
	assert.False(t, ok, "a button plays nothing on a double-click")

	_, ok = m.playlistDetailScroll(albumdetail.AddZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestPlaylistDetailMarkKeys covers the keys of the playlist detail the marks ask about: its tracks'
// but not its row, which is no album, and none while no detail shows.
func TestPlaylistDetailMarkKeys(t *testing.T) {
	t.Parallel()

	track := localTrack("Angel")
	detail := &playlistDetail{album: designtest.DetailAlbum(), list: albumdetail.List{Tracks: []sources.Track{track}}}

	assert.Equal(t, []favorites.Key{trackMark(track.Source, track.Ref)}, playlistDetailKeys(nil, detail))
	assert.Nil(t, playlistDetailKeys(nil, nil))
}
