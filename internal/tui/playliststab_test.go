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

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestDrawPlaylistsTab covers the Playlists panel. Its list has a zone per row, with the List and
// Grid buttons and the source picker. Its grid has a zone per card. The playlist detail shows with
// its back hint while it is open.
func TestDrawPlaylistsTab(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")
	st := playlists.YouTubePlayback()
	area := layout.MainPanel(layout.FullMinWidth, 36)

	// draw draws the panel on a canvas of the board's size.
	draw := func() *canvas.Canvas {
		cv := canvas.New(layout.FullMinWidth, 36, pal.Base)
		vw.lists.Draw(cv, &area, vw.frame(&st), pal)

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
	assert.True(t, list[menu.PickerZone{Menu: menu.Sources}])

	settlePlaylists(t, vw.lists, clickPlaylists(t, vw.lists, playlistsview.ToggleZone{Grid: true}))

	grid := draw()
	assert.True(t, tags(grid)[playlistsview.CardZone{Index: 0}])
	assert.Contains(t, grid.Plain(), "412 videos")

	settlePlaylists(t, vw.lists, clickPlaylists(t, vw.lists, playlistsview.ToggleZone{Grid: false}))
	openBoardPlaylist(t, vw.lists, 0)

	page := draw()
	assert.Contains(t, page.Plain(), detail.BackHint)
	assert.False(t, tags(page)[menu.PickerZone{Menu: menu.Sources}], "the detail shows no pickers")
}

// TestPlaylistDetailZones covers the clicks on the playlist detail's zones on the Playlists view. A
// click selects a video, and the wheel moves the cursor. A double-click plays from a video, and the
// back hint closes the detail. The zones are left alone on another view.
func TestPlaylistDetailZones(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	_, ok := m.viewClick(detail.RowZone{Index: 1})
	assert.False(t, ok, "no detail shows on the Albums tab")

	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	cmd, ok := m.viewClick(detail.RowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, lister.videos[2].Ref, focusedTrack(t, m).Ref)

	cmd, ok = m.viewScroll(detail.RowZone{Index: 2}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, lister.videos[3].Ref, focusedTrack(t, m).Ref)

	ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 1).Return(nil).Once()

	cmd, ok = m.doubleClick(detail.RowZone{Index: 1})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, ok = m.viewClick(detail.BackZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, m.view.lists.Detailed(), "the back hint closes the detail")

	_, ok = m.viewClick("other")
	assert.False(t, ok)

	_, ok = m.doubleClick(detail.AddZone{})
	assert.False(t, ok, "a button plays nothing on a double-click")

	_, ok = m.viewScroll(detail.AddZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestPlaylistDetailButtons covers the Play and Add to queue buttons of a playlist's detail,
// which play and add its videos as items that name the playlist as where they were queued from.
func TestPlaylistDetailButtons(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistItems(lister.videos, catalog.Origin{Source: boardYouTubeKey, Ref: playlists.LikedRef})

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	cmd, ok := m.viewClick(detail.PlayZone{Shuffle: false})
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
	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))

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

	_, ok := m.viewScroll(playlistsview.RowZone{Index: 1}, keymap.Down)
	assert.False(t, ok, "the detail's zones are no rows")
}

// TestOwnLists covers gofi's own lists and the library the view edits: no lists and no library
// without gofi's playlists, and the playlists the view edits with them.
func TestOwnLists(t *testing.T) {
	t.Parallel()

	assert.Nil(t, ownLists(&modelOptions{}))
	assert.Nil(t, ownLibrary(&modelOptions{}), "no library reaches the view as no interface at all")

	lib := ownTestLibrary(t)
	assert.NotNil(t, ownLists(&modelOptions{Playlists: lib}))
	assert.Equal(t, lib, ownLibrary(&modelOptions{Playlists: lib}))
}

// TestFoundPlaylist covers a playlist the search found, which loads from its own source through
// the TUI's playlist load. It names the playlist when its tracks do not load. The lineup hands
// the Search view each source by key, and no source for a key it does not list.
func TestFoundPlaylist(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	set := m.lineup.ForTab(sourcelist.CountAlbums, nil, "")
	origin := catalog.Origin{Source: boardYouTubeKey, Ref: "PL1"}
	items := playlistItems(lister.videos, origin)

	src, ok := set.Connection(boardYouTubeKey)
	require.True(t, ok)

	_, ok = set.Connection("gone:1")
	assert.False(t, ok, "no source has the key")

	load := func() tea.Msg {
		return m.loadPlaylistItems(src.Key, 0, func(ctx context.Context) ([]queue.Item, error) {
			return library.PlaylistItems(ctx, src.Lists, src.Warm, nil, origin)
		}, func(ctx context.Context, items []queue.Item) error { return ctrl.Add(ctx, items) })()
	}

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()

	loaded, ok := load().(tracksMsg)
	require.True(t, ok)
	assert.True(t, loaded.playlist, "a playlist's load names it")
	require.NoError(t, loaded.playErr)

	lister.listErr = errPlaylists
	failed, ok := load().(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, failed.loadErr, errPlaylists)
}

// TestPlaylistsMsgs covers the view's dialog asks the model routes: a message that asks for no
// dialog is left to the others, and an ask while gofi keeps no playlists opens none.
func TestPlaylistsMsgs(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModel(t, newFakePlaylists())

	_, ok := m.dialogAsk("other")
	assert.False(t, ok)

	_, ok = m.dialogAsk(ask.RenamePlaylistMsg{Name: "Late Night"})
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
//   - catalog.Track: the track.
func focusedTrack(t *testing.T, m *Model) catalog.Track {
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
