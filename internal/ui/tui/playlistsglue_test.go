// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
)

// TestDrawPlaylistsTab covers the Playlists panel: its list with a zone per row, the List and
// Grid buttons and the source picker, its grid with a zone per card, and the playlist detail with
// its back hint while it is open.
func TestDrawPlaylistsTab(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")
	st := designtest.YouTubePlayback()
	area := mainPanelRect(layout.FullMinWidth, 36)

	// draw draws the panel on a canvas of the board's size.
	draw := func() *canvas.Canvas {
		cv := canvas.New(layout.FullMinWidth, 36, pal.Base)
		drawPlaylistsTab(cv, &area, &st, &vw, pal)

		return cv
	}

	// tags returns the tags of the zones drawn.
	tags := func(cv *canvas.Canvas) map[any]bool {
		found := map[any]bool{}
		for _, zone := range cv.Zones() {
			found[zone.Tag] = true
		}

		return found
	}

	list := tags(draw())
	assert.True(t, list[playlistsview.RowZone{Index: 0}])
	assert.True(t, list[playlistsview.ToggleZone{Grid: true}])
	assert.True(t, list[sourcePickerZone{}])

	settlePlaylists(t, vw.lists, clickPlaylists(t, vw.lists, playlistsview.ToggleZone{Grid: true}))

	grid := draw()
	assert.True(t, tags(grid)[playlistsview.CardZone{Index: 0}])
	assert.Contains(t, grid.Plain(), "412 videos")

	settlePlaylists(t, vw.lists, clickPlaylists(t, vw.lists, playlistsview.ToggleZone{Grid: false}))
	openBoardPlaylist(t, vw.lists, 0)

	detail := draw()
	assert.Contains(t, detail.Plain(), albumdetail.BackHint)
	assert.False(t, tags(detail)[sourcePickerZone{}], "the detail shows no pickers")
}

// TestPlaylistsMenus covers the pickers of the Playlists panel's top border: the source the view
// lists, and the one order playlists list in, both named in a wide panel.
func TestPlaylistsMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")

	menus := playlistsMenus(&vw, layout.FullMinWidth-layout.SidebarWidth, pal)

	require.Len(t, menus, 5)
	assert.Equal(t, youtube.Name+" ▾", menus[1].Text)
	assert.Equal(t, "Recently added ▾", menus[4].Text)
}

// TestPlaylistDetailZones covers the clicks on the playlist detail's zones on the Playlists view:
// a click selects a video, the wheel moves the cursor, a double-click plays from a video, the back
// hint asks to go back, and the zones are left alone on another view.
func TestPlaylistDetailZones(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	_, ok := m.playlistsClick(albumdetail.RowZone{Index: 1})
	assert.False(t, ok, "no detail shows on the Albums tab")

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	cmd, ok := m.playlistsClick(albumdetail.RowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, lister.videos[2].Ref, focusedTrack(t, m).Ref)

	cmd, ok = m.playlistsScroll(albumdetail.RowZone{Index: 2}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, lister.videos[3].Ref, focusedTrack(t, m).Ref)

	ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	cmd, ok = m.playlistsDoubleClick(albumdetail.RowZone{Index: 1})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, ok = m.playlistsClick(albumdetail.BackZone{})
	require.True(t, ok)
	assert.Equal(t, albumdetail.BackMsg{}, cmd())

	_, ok = m.playlistsClick("other")
	assert.False(t, ok)

	_, ok = m.playlistsDoubleClick(albumdetail.AddZone{})
	assert.False(t, ok, "a button plays nothing on a double-click")

	_, ok = m.playlistsScroll(albumdetail.AddZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestPlaylistDetailButtons covers the Play and Add to queue buttons of a playlist's detail,
// which play and add its videos as items that name the playlist as where they were queued from.
func TestPlaylistDetailButtons(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistItems(lister.videos, playback.Origin{Source: boardYouTubeKey, Ref: designtest.LikedRef})

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	cmd, ok := m.playlistsClick(albumdetail.PlayZone{Shuffle: false})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	drain(t, m, send(m, keyRune('A')))
}

// TestPlaylistZones covers the rows, the cards and the toggle of the Playlists view through the
// model's mouse routing: a click selects a playlist, the wheel moves the cursor, a double-click
// opens its detail, and the toggle shows the list or the grid, a click on the one that shows
// changing nothing.
func TestPlaylistZones(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, _ := playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	drain(t, m, m.clickTag(playlistsview.RowZone{Index: 1}))
	assert.Equal(t, 1, m.view.lists.Cursor())

	drain(t, m, scrollTag(t, m, playlistsview.RowZone{Index: 1}, keymap.Down))
	assert.Equal(t, 2, m.view.lists.Cursor())

	assert.Nil(t, m.clickTag(playlistsview.ToggleZone{Grid: false}), "the list shows already")
	drain(t, m, m.clickTag(playlistsview.ToggleZone{Grid: true}))
	require.True(t, m.view.lists.GridOn())

	drain(t, m, m.clickTag(playlistsview.CardZone{Index: 0}))
	assert.Equal(t, 0, m.view.lists.Cursor())

	drain(t, m, scrollTag(t, m, playlistsview.CardZone{Index: 0}, keymap.Down))
	assert.Equal(t, 0, m.view.lists.Cursor(), "the three playlists fill one card row")

	drain(t, m, m.clickTag(playlistsview.CardZone{Index: 0}))
	require.True(t, m.view.lists.Detailed(), "a second click on the card opens it")
	assert.Equal(t, 0, m.view.lists.Cursor())

	drain(t, m, send(m, keyCode(tea.KeyEscape)))
	drain(t, m, m.clickTag(playlistsview.ToggleZone{Grid: false}))
	assert.False(t, m.view.lists.GridOn())

	m.pointer.last = nil

	drain(t, m, m.clickTag(playlistsview.RowZone{Index: 1}))
	drain(t, m, m.clickTag(playlistsview.RowZone{Index: 1}))
	require.True(t, m.view.lists.Detailed(), "a double-click on the row opens it")
	assert.Equal(t, 1, m.view.lists.Cursor())

	_, ok := m.playlistsScroll(playlistsview.RowZone{Index: 1}, keymap.Down)
	assert.False(t, ok, "the detail's zones are no rows")
}

// TestOwnSource covers the source of gofi's own playlists and the library the view edits: none
// without a library, and one that lists playlists alone, connected, under gofi's name.
func TestOwnSource(t *testing.T) {
	t.Parallel()

	assert.Nil(t, ownSource(&modelOptions{}))
	assert.Nil(t, ownLibrary(&modelOptions{}), "no library reaches the view as no interface at all")

	lib := ownTestLibrary(t)
	src := ownSource(&modelOptions{Playlists: lib})
	require.NotNil(t, src)
	assert.Equal(t, sources.PlaylistsKey, src.Key)
	assert.True(t, src.PlaylistsOnly)
	assert.Nil(t, src.Browser)
	assert.NotNil(t, src.Lists)
	assert.Equal(t, accounts.StatusConnected, src.Status)
	assert.Equal(t, lib, ownLibrary(&modelOptions{Playlists: lib}))
}

// TestPlaylistsSourceSet covers the source set as the Playlists view reports to it: its
// generation, the status a call reports, the count of playlists it tallies and the refresh of a
// source's cache.
func TestPlaylistsSourceSet(t *testing.T) {
	t.Parallel()

	server := &refreshingPlaylists{fakePlaylists: newFakePlaylists()}
	set := newSourceSet(t.Context(), []roster.Source{{Browser: server, Lists: server, Key: "subsonic:1", Name: "Zeta"}})
	lineup := playlistsSourceSet{set: set}

	_, gen := lineup.Generation()
	_, want := set.generation()
	assert.Equal(t, want, gen)

	lineup.Report(gen, "subsonic:1", context.DeadlineExceeded)
	assert.Equal(t, accounts.StatusOffline, set.list[0].Status)

	lineup.Tallied("subsonic:1", 11)

	count, counted := set.playlistTotal("subsonic:1")
	assert.True(t, counted)
	assert.Equal(t, 11, count)

	lineup.Refresh("subsonic:1")
	assert.Equal(t, 1, server.refreshed)
}

// TestFoundPlaylist covers a playlist the search found, which loads from its own source and
// names the playlist when its tracks do not load, and the keys of no source, which load nothing.
func TestFoundPlaylist(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistItems(lister.videos, playback.Origin{Source: boardYouTubeKey, Ref: "PL1"})

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()

	msg := m.foundPlaylist(boardYouTubeKey, "PL1", addAll)()
	loaded, ok := msg.(tracksMsg)
	require.True(t, ok)
	assert.True(t, loaded.playlist, "a playlist's load names it")
	require.NoError(t, loaded.playErr)

	lister.listErr = errPlaylists
	failed, ok := m.foundPlaylist(boardYouTubeKey, "PL1", addAll)().(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, failed.loadErr, errPlaylists)

	assert.Nil(t, m.foundPlaylist("gone:1", "PL1", addAll), "no source has the key")
	assert.Nil(t, m.foundPlaylist(sources.LocalKey, "PL1", addAll), "the local files list no playlists")
}

// TestPlaylistsMsgs covers the view's asks and outcomes the model routes: a message no part of the
// view knows is left to the others.
func TestPlaylistsMsgs(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModel(t, newFakePlaylists())

	_, ok := m.playlistsMsg("other")
	assert.False(t, ok)

	_, ok = m.playlistsMsg(playlistsview.RenameAskMsg{Name: "Late Night"})
	assert.True(t, ok)
	assert.Nil(t, m.view.dialog, "gofi keeps no playlists to rename")
}

// clickPlaylists hands a click to a Playlists view, failing the test when the view does not take
// it.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - tag: the tag of the zone.
//
// Returns:
//   - tea.Cmd: the command the click starts.
func clickPlaylists(t *testing.T, s *playlistsview.State, tag any) tea.Cmd {
	t.Helper()

	cmd, ok := s.Click(tag)
	require.True(t, ok, "the Playlists view takes %#v", tag)

	return cmd
}

// focusedTrack returns the track under the cursor of the Playlists view's detail.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - sources.Track: the track.
func focusedTrack(t *testing.T, m *Model) sources.Track {
	t.Helper()

	row, ok := m.view.lists.Focused()
	require.True(t, ok)

	return row.Track
}

// scrollTag turns the wheel over a zone of the Playlists view, as the model's mouse routing does.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - tag: the zone's tag.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: the command the step starts.
func scrollTag(t *testing.T, m *Model, tag any, key string) tea.Cmd {
	t.Helper()

	cmd, ok := m.viewScroll(tag, key)
	require.True(t, ok)

	return cmd
}
