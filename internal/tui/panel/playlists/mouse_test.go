// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	widget "github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestListZones covers the rows and the cards of the Playlists view.
//
// A click selects a playlist, the wheel over a row leaves the cursor on it, and the wheel moves the
// cursor a card at a time sideways over the grid. A double-click opens its detail, the toggle shows
// the list or the grid, and other zones are not the view's.
func TestListZones(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	lister.Listing = lister.Listing[:3]
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)

	// click hands a click to the view and lands what it starts.
	click := func(tag any) {
		cmd, ok := r.s.Click(tag)
		require.True(t, ok)
		settle(t, r.s, cmd)
	}

	click(rowZone{Index: 1})
	assert.Equal(t, 1, r.s.playlists.Cursor())

	cmd, ok := r.s.Scroll(rowZone{Index: 1}, keymap.Down)
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, 1, r.s.playlists.Cursor(), "every playlist fits, so the list stays")

	click(toggleZone{Grid: true})
	require.True(t, r.s.grid.On())

	click(toggleZone{Grid: true})
	assert.True(t, r.s.grid.On(), "the grid shows already")

	click(cardZone{Index: 0})
	assert.Equal(t, 0, r.s.playlists.Cursor())

	cmd, ok = r.s.Scroll(cardZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, 0, r.s.playlists.Cursor(), "the three playlists fill one card row")

	cmd, ok = r.s.ScrollSideways(cardZone{Index: 0}, keymap.Right)
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, 1, r.s.playlists.Cursor(), "a sideways step moves a card")

	cmd, _ = r.s.ScrollSideways(cardZone{Index: 0}, keymap.Left)
	settle(t, r.s, cmd)
	assert.Equal(t, 0, r.s.playlists.Cursor())
	assert.False(t, second(r.s.ScrollSideways(rowZone{Index: 0}, keymap.Right)), "a row has no sideways")

	cmd, ok = r.s.DoubleClick(cardZone{Index: 0})
	require.True(t, ok)
	settle(t, r.s, cmd)
	require.True(t, r.s.detailed())
	assert.Equal(t, 0, r.s.playlists.Cursor())

	r.s.close()
	click(toggleZone{Grid: false})
	assert.False(t, r.s.grid.On())

	cmd, ok = r.s.DoubleClick(rowZone{Index: 1})
	require.True(t, ok)
	settle(t, r.s, cmd)
	require.True(t, r.s.detailed())
	assert.Equal(t, 1, r.s.playlists.Cursor())

	r.s.close()

	for _, handled := range []bool{
		second(r.s.Click("other")), second(r.s.DoubleClick("other")), second(r.s.Scroll("other", keymap.Down)),
	} {
		assert.False(t, handled)
	}
}

// TestScrollTo covers a press or a drag on the list's scrollbar.
//
// It shows the window it scrolls to with the cursor left on its playlist. The window of another bar
// is not the view's, and while a detail shows, a window of the list's bar goes to the detail, which
// does not take it.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	r.s.playlists.Point(1)

	cmd, ok := r.s.ScrollTo(scrollbar.To{ID: listBar{}, First: 4, Visible: 5})
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, 4, r.s.playlists.Visible(5).Offset)
	assert.Equal(t, 1, r.s.playlists.Cursor())

	_, ok = r.s.ScrollTo(scrollbar.To{ID: "other", First: 0, Visible: 5})
	assert.False(t, ok)

	r.openAt(t, 0)

	_, ok = r.s.ScrollTo(scrollbar.To{ID: listBar{}, First: 0, Visible: 5})
	assert.False(t, ok, "the detail's bar is another")
}

// TestScrollToGrid covers a press or a drag on the grid's scrollbar, in a panel one card row tall.
// The grid shows the card rows from the one nearest the row the bar scrolls to, and the cursor is
// left on its playlist.
func TestScrollToGrid(t *testing.T) {
	t.Parallel()

	// height fits one card row, at 13 rows tall inside the border.
	const height = 16

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	r.s.grid.Key(keymap.ViewToggle, r.s.playlists)
	r.s.grid.Fit(fullWidth, height)

	pal := designtest.Palette(t)
	frame := view.Frame{Playback: new(playlists.YouTubePlayback()), Marks: favoriteRefs{}, Control: nil, Covers: noCovers{}}
	cv := canvas.New(fullWidth, height, pal.Base)
	r.s.panel(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: height}, &frame, boardLook(pal, "YouTube"), pal)

	var bar scrollbar.Zone

	for _, zone := range cv.Zones() {
		if found, ok := zone.Tag.(scrollbar.Zone); ok {
			bar = found
		}
	}

	require.NotNil(t, bar.ID, "the playlists run past one card row")

	cmd, ok := r.s.ScrollTo(scrollbar.To{ID: bar.ID, First: bar.Visible, Visible: bar.Visible})
	require.True(t, ok)
	settle(t, r.s, cmd)

	first, cards := r.s.grid.Span(fullWidth, height, r.s.playlists.Cursor(), r.s.playlists.Bound())
	assert.Equal(t, cards, first, "the second card row shows")
	assert.Zero(t, r.s.playlists.Cursor())
}

// TestScrollBackground covers the wheel over the blank part of the panel. While the grid shows, it
// scrolls the grid a card row and leaves the cursor on its playlist. While the list shows, it is
// left to the caller.
func TestScrollBackground(t *testing.T) {
	t.Parallel()

	// height fits one card row, at 13 rows tall inside the border.
	const height = 16

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	_, ok := r.s.Scroll(view.BackgroundZone{}, keymap.Down)
	assert.False(t, ok, "the list leaves its background to the caller")

	r.s.grid.Key(keymap.ViewToggle, r.s.playlists)
	r.s.grid.Fit(fullWidth, height)

	cmd, ok := r.s.Scroll(view.BackgroundZone{}, keymap.Down)
	require.True(t, ok)
	settle(t, r.s, cmd)

	first, cards := r.s.grid.Span(fullWidth, height, r.s.playlists.Cursor(), r.s.playlists.Bound())
	assert.Equal(t, cards, first, "the second card row shows")
	assert.Zero(t, r.s.playlists.Cursor())
}

// TestContext covers a right click on a playlist's row or card selecting it and giving its title
// with Open, Play, Shuffle, and Add to queue.
//
// A playlist of a source's own has no Rename… or Delete…. A zone that is not a playlist's has no
// menu. While the detail shows, a right click of its row gives the detail's menu of the row, titled
// with the row.
func TestContext(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)

	own, cmd, ok := r.s.Context(rowZone{Index: 1})
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, 1, r.s.playlists.Cursor())
	assert.Equal(t, view.ContextMenu{Title: lister.Listing[1].Title, Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.OpenLabel, Key: keymap.Enter},
		{Ask: playMsg{shuffle: false}, Label: caption.PlayLabel, Key: ""},
		{Ask: playMsg{shuffle: true}, Label: caption.ShuffleLabel, Key: ""},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
	}}, own)

	_, _, ok = r.s.Context(toggleZone{Grid: true})
	assert.False(t, ok)

	cmd, _ = r.s.DoubleClick(rowZone{Index: 1})
	settle(t, r.s, cmd)
	require.True(t, r.s.detailed())

	_, _, ok = r.s.Context(rowZone{Index: 0})
	assert.False(t, ok, "the detail shows")

	own, cmd, ok = r.s.Context(widget.RowZone{Index: 1})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, lister.Tracks[1].Title, own.Title, "the detail's menu of its row")
}

// TestContextServer covers the menu of a server playlist's row. A playlist its server lets the user
// change offers Rename… and Delete… after the entries that play it. A read-only one offers no more
// than those.
func TestContextServer(t *testing.T) {
	t.Parallel()

	lister := &playlists.PlaylistLister{Listing: playlists.ServerPlaylistRows()}
	server := serverSource(lister)
	server.Editor = &playlists.PlaylistEditor{Err: nil, Edits: nil}

	r := newRig(t, nil, server)
	r.open(t)

	playing := view.CollectionEntries(playMsg{shuffle: false}, playMsg{shuffle: true})

	own, cmd, ok := r.s.Context(rowZone{Index: 0})
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, append(playing,
		menu.ContextItem{Ask: nil, Label: caption.RenameLabel, Key: keymap.Edit},
		menu.ContextItem{Ask: nil, Label: caption.DeleteLabel, Key: keymap.Remove},
	), own.Entries)

	own, cmd, ok = r.s.Context(rowZone{Index: 2})
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, playing, own.Entries, "a read-only playlist keeps its name and stays")
}

// TestDetailZones covers the zones of the detail.
//
// A click selects a video, a double-click plays from it, and the wheel leaves the cursor on it. Play and
// Shuffle play the playlist from its first video, and Shuffle turns shuffle on. Add to queue adds the
// playlist, and the back hint asks to go back. The list's zones and the buttons' double-clicks are not
// the detail's.
func TestDetailZones(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	items := queue.OfList(playlists.LikedTracks(), catalog.Origin{Source: accounts.YouTubeKey, Ref: playlists.LikedRef})

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		r.ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	cmd, ok := r.s.Click(widget.RowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, items[2].Title, focusedTitle(r))

	cmd, ok = r.s.Scroll(widget.RowZone{Index: 2}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, items[2].Title, focusedTitle(r), "the wheel leaves the cursor on its track")

	cmd, ok = r.s.DoubleClick(widget.RowZone{Index: 1})
	require.True(t, ok)
	assert.Empty(t, settle(t, r.s, cmd))

	buttons := []any{widget.PlayZone{Shuffle: false}, widget.PlayZone{Shuffle: true}, widget.AddZone{}}

	for _, zone := range buttons {
		cmd, ok = r.s.Click(zone)
		require.True(t, ok)
		assert.Empty(t, settle(t, r.s, cmd))
	}

	assert.False(t, second(r.s.Click(rowZone{Index: 0})), "the list's rows are hidden")
	assert.False(t, second(r.s.DoubleClick(widget.AddZone{})), "a button plays nothing on a double-click")
	assert.False(t, second(r.s.Scroll(widget.AddZone{}, keymap.Down)))

	r.s.askDetail((*detail.Detail).Reload)

	cmd, ok = r.s.Click(widget.PlayZone{Shuffle: false})
	assert.True(t, ok)
	assert.Nil(t, cmd, "nothing plays before the videos load")

	cmd, ok = r.s.Click(widget.BackZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, r.s.detailed(), "the back hint closes the detail")
}

// second returns the second of two results, whether a zone was the view's.
//
// Parameters:
//   - handled: whether the zone was the view's.
//
// Returns:
//   - bool: the same value.
func second[T any](_ T, handled bool) bool {
	return handled
}

// TestBackground covers a right click on the panel's background giving the Playlists view's own
// menu. On a source's playlists, its entries are Show as grid, Sort…, Source…, Find…, and Refresh.
// While a detail shows, the click opens nothing.
func TestBackground(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)

	own, cmd, ok := r.s.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, view.ContextMenu{
		Title: title, Entries: append([]menu.ContextItem{
			view.LayoutEntry(caption.ShowGridLabel), view.SortEntry(),
		}, view.BrowseEntries()...), Places: nil,
	}, own)

	cmd, _ = r.s.DoubleClick(rowZone{Index: 1})
	settle(t, r.s, cmd)
	require.True(t, r.s.detailed())

	_, _, ok = r.s.Context(view.BackgroundZone{})
	assert.False(t, ok, "the detail shows")
}

// TestCursorZone covers the zone the menu key opens a menu at, which is the playlist's row, or the
// row under the detail's cursor while the detail shows.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)

	_, cmd, ok := r.s.Context(rowZone{Index: 1})
	require.True(t, ok)
	settle(t, r.s, cmd)
	assert.Equal(t, rowZone{Index: 1}, r.s.CursorZone())

	cmd, _ = r.s.DoubleClick(rowZone{Index: 1})
	settle(t, r.s, cmd)
	require.True(t, r.s.detailed())
	assert.Equal(t, widget.RowZone{Index: 0}, r.s.CursorZone(), "the detail")
}
