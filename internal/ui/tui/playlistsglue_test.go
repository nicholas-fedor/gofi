// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// TestDrawPlaylistsTab covers the Playlists panel. Its list has a zone per row, with the List and
// Grid buttons and the source picker. Its grid has a zone per card. The playlist detail shows with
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

	page := draw()
	assert.Contains(t, page.Plain(), detail.BackHint)
	assert.False(t, tags(page)[sourcePickerZone{}], "the detail shows no pickers")
}

// TestPlaylistsMenus covers the pickers of the Playlists panel's top border: the source the view
// lists and the one order playlists list in. A wide panel names both.
func TestPlaylistsMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")

	menus := playlistsMenus(&vw, layout.FullMinWidth-layout.SidebarWidth, pal)

	require.Len(t, menus, 5)
	assert.Equal(t, youtubekind.Name+" ▾", menus[1].Text)
	assert.Equal(t, "Recently added ▾", menus[4].Text)
}

// TestPlaylistDetailZones covers the clicks on the playlist detail's zones on the Playlists view. A
// click selects a video, and the wheel moves the cursor. A double-click plays from a video, and the
// back hint asks to go back. The zones are left alone on another view.
func TestPlaylistDetailZones(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	_, ok := m.playlistsClick(detail.RowZone{Index: 1})
	assert.False(t, ok, "no detail shows on the Albums tab")

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	cmd, ok := m.playlistsClick(detail.RowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, lister.videos[2].Ref, focusedTrack(t, m).Ref)

	cmd, ok = m.playlistsScroll(detail.RowZone{Index: 2}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, lister.videos[3].Ref, focusedTrack(t, m).Ref)

	ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	cmd, ok = m.playlistsDoubleClick(detail.RowZone{Index: 1})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, ok = m.playlistsClick(detail.BackZone{})
	require.True(t, ok)
	assert.Equal(t, detail.BackMsg{}, cmd())

	_, ok = m.playlistsClick("other")
	assert.False(t, ok)

	_, ok = m.playlistsDoubleClick(detail.AddZone{})
	assert.False(t, ok, "a button plays nothing on a double-click")

	_, ok = m.playlistsScroll(detail.AddZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestPlaylistDetailButtons covers the Play and Add to queue buttons of a playlist's detail,
// which play and add its videos as items that name the playlist as where they were queued from.
func TestPlaylistDetailButtons(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistItems(lister.videos, media.Origin{Source: boardYouTubeKey, Ref: designtest.LikedRef})

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	cmd, ok := m.playlistsClick(detail.PlayZone{Shuffle: false})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	drain(t, m, send(m, keyRune('A')))
}

// TestPlaylistZones covers the rows, the cards and the toggle of the Playlists view through the
// model's mouse routing. A click selects a playlist, and the wheel moves the cursor. A double-click
// opens its detail. The toggle shows the list or the grid, and a click on the one that shows
// changes nothing.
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

// TestOwnSource covers the source of gofi's own playlists and the library the view edits. There is
// no source, and no lists, without a library. With one, the source lists gofi's own lists alone,
// connected, under gofi's name.
func TestOwnSource(t *testing.T) {
	t.Parallel()

	assert.Nil(t, ownLists(&modelOptions{}))
	assert.Nil(t, ownSource(nil))
	assert.Nil(t, ownLibrary(&modelOptions{}), "no library reaches the view as no interface at all")

	lib := ownTestLibrary(t)
	lists := ownLists(&modelOptions{Playlists: lib})
	src := ownSource(lists)
	require.NotNil(t, src)
	assert.Same(t, lists, src.Lists)
	assert.Equal(t, source.PlaylistsKey, src.Key)
	assert.True(t, src.PlaylistsOnly)
	assert.Nil(t, src.Browser)
	assert.Equal(t, source.StatusConnected, src.Status)
	assert.Equal(t, lib, ownLibrary(&modelOptions{Playlists: lib}))
}

// TestPlaylistsSourceSet covers the lineup as the Playlists view reports to it: its
// generation, the status a call reports, the count of playlists it tallies and the refresh of a
// source's cache.
func TestPlaylistsSourceSet(t *testing.T) {
	t.Parallel()

	server := &refreshingPlaylists{fakePlaylists: newFakePlaylists()}
	set := newLineup(t.Context(), []source.Connection{withCapabilities(source.Connection{Browser: server, Lists: server, Key: "subsonic:1", Name: "Zeta"})})
	lineup := viewLineup{lineup: set, kind: kindPlaylists}

	_, gen := lineup.Generation()
	_, want := set.generation()
	assert.Equal(t, want, gen)

	lineup.Report(gen, "subsonic:1", context.DeadlineExceeded)
	assert.Equal(t, source.StatusOffline, set.list[0].Status)

	lineup.Tallied("subsonic:1", 11)

	count, counted := set.playlistTotal("subsonic:1")
	assert.True(t, counted)
	assert.Equal(t, 11, count)

	lineup.Refresh("subsonic:1")
	assert.Equal(t, 1, server.refreshed)
}

// TestFoundPlaylist covers a playlist the search found, which loads from its own source. It names
// the playlist when its tracks do not load. The test also covers the keys of no source, which load
// nothing.
func TestFoundPlaylist(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistItems(lister.videos, media.Origin{Source: boardYouTubeKey, Ref: "PL1"})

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
	assert.Nil(t, m.foundPlaylist(source.LocalKey, "PL1", addAll), "the local files list no playlists")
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
//   - media.Track: the track.
func focusedTrack(t *testing.T, m *Model) media.Track {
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
