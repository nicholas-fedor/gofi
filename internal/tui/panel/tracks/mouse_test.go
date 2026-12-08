// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestClick covers a click on a row, which puts the cursor on its track and leaves the rows that
// show where they are. A click on a zone that is not the view's is left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	cmd, ok := state.Click(rowZone{Index: 7})
	require.True(t, ok)
	landTrackPages(t, state, cmd)
	assert.Equal(t, 7, state.list.Cursor())
	assert.Equal(t, 0, state.list.Visible(boardRows).Offset)

	cmd, ok = state.Click(struct{}{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestContext covers a right click on a row selecting its track, as a click does, and giving the
// track's title and the view's own entries of its context menu. A zone that is not a row has no
// menu.
func TestContext(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	own, cmd, ok := state.Context(rowZone{Index: 7})
	require.True(t, ok)
	landTrackPages(t, state, cmd)
	assert.Equal(t, 7, state.list.Cursor())

	row, _ := state.Focused()
	require.NotEmpty(t, row.Title())
	assert.Equal(t, row.Title(), own.Title)
	assert.Equal(t, []menu.ContextItem{
		{Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: view.PlayNextMsg{}, Label: caption.PlayNextLabel},
		{Label: caption.AddToQueueLabel, Key: keymap.Add},
		{Label: caption.AddAlbumLabel, Key: keymap.AddAlbum},
	}, own.Entries)

	own, cmd, ok = state.Context(struct{}{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Zero(t, own)
}

// TestPick covers a click with ctrl or shift held: ctrl picks the track and shift the tracks from
// the anchor, moving the cursor. A plain click then drops them. A zone that is not a row is left to
// the caller.
func TestPick(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	cmd, ok := state.Pick(rowZone{Index: 2}, view.PickOne)
	require.True(t, ok)
	landTrackPages(t, state, cmd)

	cmd, ok = state.Pick(rowZone{Index: 5}, view.PickRange)
	require.True(t, ok)
	landTrackPages(t, state, cmd)
	assert.Equal(t, 5, state.list.Cursor())
	assert.Len(t, state.Picked(), 4)

	cmd, ok = state.Pick(struct{}{}, view.PickOne)
	assert.False(t, ok)
	assert.Nil(t, cmd)

	_, ok = state.Click(rowZone{Index: 9})
	require.True(t, ok)
	assert.Nil(t, state.Picked(), "a plain click drops the tracks picked")
}

// TestContextPicked covers a right click with tracks picked. On a track picked, the menu acts on
// them all, titled with their count, without Add album. On a track not picked, it drops them and
// gives the track's own menu.
func TestContextPicked(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	for _, index := range []int{3, 6} {
		_, ok := state.Pick(rowZone{Index: index}, view.PickOne)
		require.True(t, ok)
	}

	own, _, ok := state.Context(rowZone{Index: 6})
	require.True(t, ok)
	assert.Equal(t, "2 tracks", own.Title)
	assert.Equal(t, view.PlayEntries(), own.Entries)
	assert.Len(t, state.Picked(), 2)

	own, _, ok = state.Context(rowZone{Index: 8})
	require.True(t, ok)
	assert.Nil(t, state.Picked())
	assert.Equal(t, view.TrackEntries(), own.Entries)
}

// TestDoubleClick covers a double-click on a row playing from its track, as enter does. One on
// a zone that is not the view's is left to the caller.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	state, browser, ctrl := shownTracks(t, 3, 3)

	ctrl.EXPECT().Play(mock.Anything, []queue.Item{queue.ItemOf(browser.Listing[2])}, 0).Return(nil).Once()

	cmd, ok := state.DoubleClick(rowZone{Index: 2})
	require.True(t, ok)
	assert.Equal(t, 2, state.list.Cursor())

	msgs := runCommands(cmd)
	assert.Equal(t, []tea.Msg{nil}, msgs, "the play goes through")

	_, ok = state.DoubleClick(struct{}{})
	assert.False(t, ok)
}

// TestScroll covers the wheel over a row, which scrolls the list 3 rows and leaves the cursor on
// its track. The wheel over a zone that is not the view's is left to the caller.
func TestScroll(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	cmd, ok := state.Scroll(rowZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	landTrackPages(t, state, cmd)
	assert.Equal(t, 0, state.list.Cursor())
	assert.Equal(t, 3, state.list.Visible(13).Offset)

	_, ok = state.Scroll(struct{}{}, keymap.Up)
	assert.False(t, ok)
	assert.Equal(t, 3, state.list.Visible(13).Offset)
}

// TestScrollTo covers a press or a drag on the view's scrollbar, which shows the window it chose
// with the cursor left on its track, and the window of another bar, which the view does not take.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	cmd, ok := state.ScrollTo(scrollbar.To{ID: listBar{}, First: 100, Visible: 13})
	require.True(t, ok)
	landTrackPages(t, state, cmd)
	assert.Equal(t, 100, state.list.Visible(13).Offset)
	assert.Equal(t, 0, state.list.Cursor())

	_, ok = state.ScrollTo(scrollbar.To{ID: "other", First: 0, Visible: 13})
	assert.False(t, ok)
	assert.Equal(t, 100, state.list.Visible(13).Offset)
}

// runCommands runs a command and the commands of every batch it delivers, and returns the messages
// that are not batches.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages, in order.
func runCommands(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()

	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}

	var msgs []tea.Msg

	for _, each := range batch {
		msgs = append(msgs, runCommands(each)...)
	}

	return msgs
}

// TestBackground covers a right click on the panel's background giving the Tracks view's own menu:
// Sort…, Source…, Find… and Refresh.
func TestBackground(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	own, cmd, ok := state.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, view.ContextMenu{
		Title: title, Entries: append([]menu.ContextItem{view.SortEntry()}, view.BrowseEntries()...), Places: nil,
	}, own)
}

// TestCursorZone covers the zone the menu key opens a menu at: the row of the track under the
// cursor.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	_, _, ok := state.Context(rowZone{Index: 7})
	require.True(t, ok)
	assert.Equal(t, rowZone{Index: 7}, state.CursorZone())
}
