// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists_test

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Copy the Playlists view shows, which the tests find on the frame.
const (
	// playLabel is the Play button of a playlist's detail.
	playLabel = "▶ Play"
	// addLabel is the Add to queue button of a playlist's detail.
	addLabel = "+ Add to queue"
	// listLabel is the toolbar's button that shows the playlists as a list.
	listLabel = "≡ List"
	// gridLabel is the toolbar's button that shows the playlists as a grid of cards.
	gridLabel = "▦ Grid"
	// otherToast is the title of a toast a test sends, which requests no dialog.
	otherToast = "Other news"
	// renameTitle is the title of the Rename playlist dialog.
	renameTitle = "Rename playlist"
)

// TestPlaylistDetailZones covers the clicks on the playlist detail's zones on the Playlists view.
//
// A click selects a video, and the wheel scrolls past it and back with the cursor left on it. A
// double-click plays from a video, and the back hint closes the detail. A button plays nothing on a
// double-click and does not move the cursor under the wheel.
func TestPlaylistDetailZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		videos := lister.lists.Tracks
		r := playlistsRig(t, lister)

		r.Press(panelview.TabPlaylists.Key(), keymap.Enter)
		require.True(t, detailed(r))

		titles := make([]string, 0, 5)
		for i := range 5 {
			titles = append(titles, videos[i].Title)
		}

		r.Click(r.Cell(videos[2].Title))
		assert.Equal(t, []string{videos[2].Title}, selected(t, r, titles...))

		col, row := r.Cell(videos[2].Title)
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Empty(t, selected(t, r, titles...), "the list scrolled 3 rows, past the selected video")

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelUp, Mod: 0})
		assert.Equal(t, []string{videos[2].Title}, selected(t, r, titles...), "the cursor stayed on its video")

		r.Ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 1).Return(nil).Once()

		col, row = r.Cell(videos[1].Title)
		r.Click(col, row)
		r.Click(col, row)

		r.Ctrl.EXPECT().Add(mock.Anything, mock.AnythingOfType("[]queue.Item")).Return(nil).Twice()

		col, row = r.Cell(addLabel)
		r.Click(col, row)
		r.Click(col, row)
		r.Ctrl.AssertNumberOfCalls(t, "Play", 1)
		assert.True(t, detailed(r), "a button plays nothing on a double-click")

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Equal(t, []string{videos[1].Title}, selected(t, r, titles...), "the wheel over a button moves no cursor")

		r.ClickText(detail.BackHint)
		assert.False(t, detailed(r), "the back hint closes the detail")

		before := r.Frame()
		r.Click(boardWidth-3, fullTop+20)
		assert.Equal(t, before, r.Frame(), "a cell with no zone changes nothing")
	})
}

// TestPlaylistDetailButtons covers the Play and Add to queue buttons of a playlist's detail, which
// play and add its videos as items that name the playlist as where they were queued from.
func TestPlaylistDetailButtons(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		r := playlistsRig(t, lister)
		items := playlistItems(lister.lists.Tracks, catalog.Origin{Source: accountstest.YouTubeKey, Ref: playliststest.LikedRef})

		mock.InOrder(
			r.Ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
		)

		r.Press(panelview.TabPlaylists.Key(), keymap.Enter)
		require.True(t, detailed(r))

		r.Click(r.Cell(playLabel))
		r.Press(keymap.AddAlbum)
	})
}

// TestPlaylistDetailPlayNext covers Play next in the context menu of a playlist's video, which has
// that video play right after what plays, as an item queued from the playlist.
func TestPlaylistDetailPlayNext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		r := playlistsRig(t, lister)
		items := playlistItems(lister.lists.Tracks, catalog.Origin{Source: accountstest.YouTubeKey, Ref: playliststest.LikedRef})

		r.Press(panelview.TabPlaylists.Key(), keymap.Enter)
		require.True(t, detailed(r))

		r.Ctrl.EXPECT().PlayNext(mock.Anything, items[1:2]).Return(nil).Once()
		r.RightClick(r.Cell(items[1].Title))
		r.ClickText("Play next")
	})
}

// TestPlaylistZones covers the rows, the cards, and the toggle of the Playlists view through the
// TUI's mouse routing.
//
// A click selects a playlist, a double-click opens its detail, and the wheel leaves the cursor on
// it. The toggle shows the list or the grid, and a click on the one that shows changes nothing.
func TestPlaylistZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		titles := playlistTitles(lister)
		r := playlistsRig(t, lister)
		r.Press(panelview.TabPlaylists.Key())

		col, row := r.Cell(titles[1])
		r.Click(col, row)
		assert.Equal(t, []string{titles[1]}, selected(t, r, titles...))

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Equal(t, []string{titles[1]}, selected(t, r, titles...))

		listed := r.Frame()
		r.Click(r.Cell(listLabel))
		assert.Equal(t, listed, r.Frame(), "the list shows already")

		r.Click(r.Cell(gridLabel))
		require.Contains(t, r.Frame(), "412 videos", "the grid shows")

		col, row = r.Cell(titles[0])
		r.Click(col, row)
		assert.Equal(t, []string{titles[0]}, cardsUnder(t, r))

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Equal(t, []string{titles[0]}, cardsUnder(t, r), "the three playlists fill one card row")

		r.Click(col, row)
		require.True(t, detailed(r), "a second click on the card opens it")
		assert.Contains(t, r.Lines()[0], "gofi › Playlists › "+titles[0])

		r.Press(keymap.Esc)
		r.Click(r.Cell(listLabel))
		assert.NotContains(t, r.Frame(), "412 videos", "the list shows")

		col, row = r.Cell(titles[1])
		r.ClickAlone(col, row)
		r.Click(col, row)
		require.True(t, detailed(r), "a double-click on the row opens it")
		assert.Contains(t, r.Lines()[0], "gofi › Playlists › "+titles[1])

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		r.Press(keymap.Esc)
		assert.Equal(t, []string{titles[1]}, selected(t, r, titles...), "the detail's zones are no rows")
	})
}

// TestOwnLists covers gofi's own lists and the library the view edits.
//
// Without gofi's playlists, the source menu lists no gofi and no dialog edits a playlist. With
// them, the view lists gofi's playlists and edits them.
func TestOwnLists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := playlistsRig(t, newFakeLister())
		r.Press(panelview.TabPlaylists.Key(), keymap.SourceMenu)
		assert.Equal(t, []string{"YouTube"}, menuNames(t, r), "no lists without gofi's playlists")

		r.Press(keymap.Esc)
		r.Send(ask.RenamePlaylistMsg{Name: "Late Night"})
		assert.NotContains(t, r.Frame(), renameTitle, "no library reaches the view as no interface at all")

		lib := ownLibrary(t)

		_, err := lib.Create(t.Context(), "Late Night")
		require.NoError(t, err)

		r = playlistsRigWith(t, boardFiles(), lib, youtubeSource(newFakeLister()))
		r.Press(panelview.TabPlaylists.Key())
		assert.Contains(t, r.Frame(), "Late Night", "the view lists gofi's playlists")

		r.Send(ask.RenamePlaylistMsg{Name: "Late Night"})
		require.Contains(t, r.Frame(), renameTitle)

		r.Press(keymap.Space, "2", keymap.Enter)

		listed, err := lib.List(t.Context(), playlists.DefaultSort)
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, "Late Night 2", listed[0].Name, "the view edits gofi's playlists")
	})
}

// TestFoundPlaylist covers a playlist the search found, which loads from its own source through the
// TUI's playlist load.
//
// When its tracks do not load, the toast reads "Could not load playlist". The load finds each
// source by key, and finds none for a key the TUI does not list.
func TestFoundPlaylist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		youtube := youtubeSource(lister)
		youtube.Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{Playlists: []catalog.Playlist{
			{Source: accountstest.YouTubeKey, Ref: "PL1", Title: "Found Mix", Owner: "nick", Count: 20, Smart: false, ReadOnly: false},
			{Source: "gone:1", Ref: "PL2", Title: "Gone Mix", Owner: "nick", Count: 3, Smart: false, ReadOnly: false},
		}}, nil)}

		r := playlistsRigWith(t, boardFiles(), nil, youtube)
		origin := catalog.Origin{Source: accountstest.YouTubeKey, Ref: "PL1"}

		r.Press(keymap.Search, "m", "i", "x", keymap.Down)
		require.Equal(t, []string{"Found Mix"}, selected(t, r, "Found Mix", "Gone Mix"))

		r.Ctrl.EXPECT().Add(mock.Anything, playlistItems(lister.lists.Tracks, origin)).Return(nil).Once()
		r.Press(keymap.Add)
		assert.Equal(t, []string{"PL1"}, lister.lists.Asked, "the playlist loads from its own source")
		assert.NotContains(t, r.Frame(), ask.PlaylistTitle)

		r.Press(keymap.ListDown)
		require.Equal(t, []string{"Gone Mix"}, selected(t, r, "Found Mix", "Gone Mix"))
		assert.Nil(t, r.Pressed(keymap.Add), "no source has the key")
		assert.Equal(t, []string{"PL1"}, lister.lists.Asked, "no source has the key")

		lister.lists.Err = errPlaylists

		r.Press(keymap.ListUp, keymap.Add)
		assert.Equal(t, []string{"PL1", "PL1"}, lister.lists.Asked)
		assert.Contains(t, r.Frame(), ask.PlaylistTitle, "a playlist's load names it")
	})
}

// TestPlaylistsMsgs covers the TUI routing the view's requests for a dialog.
//
// A message that requests no dialog is left to the others. A toast is such a message, and it shows
// until its timer runs. A request while gofi keeps no playlists opens no dialog.
func TestPlaylistsMsgs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := playlistsRig(t, newFakeLister())
		require.NotContains(t, r.Frame(), otherToast)

		r.Update(ask.ToastMsg{Kind: ask.Info, Title: otherToast})
		assert.Contains(t, r.Frame(), otherToast, "a message that asks for no dialog is left to the others")

		r.Send(ask.RenamePlaylistMsg{Name: "Late Night"})
		assert.NotContains(t, r.Frame(), renameTitle, "gofi keeps no playlists to rename")
	})
}

// cardsUnder returns the titles the Playlists view's grid shows on the cards under the cursor,
// which draws a card's title in the accent.
//
// The cards show the first three of the YouTube board's playlists, the third with its title cut
// short.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - []string: the titles the cards under the cursor show, in the grid's order.
func cardsUnder(t *testing.T, r *rig.Rig) []string {
	t.Helper()

	accent := designtest.Palette(t).Accent.FG

	var under []string

	for _, shown := range []string{"Liked Music", "Liked Videos", "Late Night Trip"} {
		col, row := r.Cell(shown)
		if drawnIn(t, r, col, row, accent) {
			under = append(under, shown)
		}
	}

	return under
}
