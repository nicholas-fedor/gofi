// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	widget "github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// TestDetailContext covers a right click on a track's row selecting it, as a click does, and giving
// the track's title and the detail's own entries of its menu. A zone that is no row gives none.
func TestDetailContext(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	own, cmd, ok := s.Context(widget.RowZone{Index: 3})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 3, s.list.Pos.Cursor)
	assert.Equal(t, view.ContextMenu{Title: "Inertia Creeps", Entries: view.TrackEntries()}, own)

	_, _, ok = s.Context(widget.BackZone{})
	assert.False(t, ok)
}

// TestDetailPick covers clicks with ctrl or shift held on the tracks' rows, which pick them, the
// menu of a track picked, which acts on them all, and a plain click, which drops them. A zone that
// is no row is left alone.
func TestDetailPick(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	_, ok := s.Pick(widget.RowZone{Index: 2}, view.PickOne)
	require.True(t, ok)

	_, ok = s.Pick(widget.RowZone{Index: 4}, view.PickRange)
	require.True(t, ok)
	assert.Equal(t, 4, s.list.Pos.Cursor)
	assert.Len(t, s.Picked(), 3)

	_, ok = s.Pick(widget.BackZone{}, view.PickOne)
	assert.False(t, ok)

	own, _, ok := s.Context(widget.RowZone{Index: 3})
	require.True(t, ok)
	assert.Equal(t, view.ContextMenu{Title: "3 tracks", Entries: view.PlayEntries()}, own)

	own, _, ok = s.Context(widget.RowZone{Index: 6})
	require.True(t, ok)
	assert.Equal(t, view.TrackEntries(), own.Entries, "a track not picked drops them")
	assert.Nil(t, s.Picked())

	_, ok = s.Pick(widget.RowZone{Index: 1}, view.PickOne)
	require.True(t, ok)

	_, ok = s.Click(widget.RowZone{Index: 5})
	require.True(t, ok)
	assert.Nil(t, s.Picked(), "a plain click drops them")
}

// TestDetailClick covers these clicks:
//   - a click on a row puts the cursor on its track.
//   - Play plays the album from its first track.
//   - Shuffle turns shuffle on and then does the same.
//   - Add to queue adds the album.
//   - the back hint asks to go back.
//   - the artist asks to open the artist's albums.
//   - a zone of no detail is left alone.
func TestDetailClick(t *testing.T) {
	t.Parallel()

	items := queue.Of(library.DetailTracks())
	ctrl := viewmocks.NewMockPlayer(t)
	s := loadedDetail(t, ctrl, 15)

	cmd, ok := s.Click(widget.RowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.list.Pos.Cursor)

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	for _, zone := range []any{widget.PlayZone{Shuffle: false}, widget.PlayZone{Shuffle: true}, widget.AddZone{}} {
		cmd, ok = s.Click(zone)
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.Nil(t, cmd())
	}

	cmd, ok = s.Click(widget.BackZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)

	_, open := s.Album()
	assert.False(t, open, "the back hint closes the detail")

	artist := catalog.Artist{Source: "subsonic:3", Ref: "ar-9", Name: "Massive Attack"}

	cmd, ok = s.Click(artistZone{artist: artist})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, view.OpenArtistMsg{Artist: artist}, cmd())

	cmd, ok = s.Click("other")
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestDetailClickBeforeTracks covers the buttons doing nothing while the tracks have not loaded.
func TestDetailClickBeforeTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	for _, zone := range []any{widget.PlayZone{Shuffle: false}, widget.PlayZone{Shuffle: true}, widget.AddZone{}} {
		cmd, ok := s.Click(zone)

		assert.True(t, ok)
		assert.Nil(t, cmd)
	}
}

// TestDetailDoubleClick covers a double-click on a track selecting it and playing the album from it, and
// a zone the detail plays nothing from.
func TestDetailDoubleClick(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 1).Return(nil).Once()

	s := loadedDetail(t, ctrl, 15)

	cmd, ok := s.DoubleClick(widget.RowZone{Index: 1})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	assert.Equal(t, 1, s.list.Pos.Cursor)

	_, ok = s.DoubleClick(widget.AddZone{})
	assert.False(t, ok)
}

// TestDetailScroll covers the wheel over a track, which scrolls the tracks 3 rows and leaves the
// cursor on its track, and the wheel elsewhere.
func TestDetailScroll(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	cmd, ok := s.Scroll(widget.RowZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 0, s.list.Pos.Cursor)
	assert.Equal(t, max(min(3, len(s.list.Tracks)-s.list.Rows), 0), s.list.Pos.Offset)

	_, ok = s.Scroll(widget.BackZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestDetailScrollTo covers a press or a drag on the detail's scrollbar, drawn where its tracks
// overflow a short panel. It shows the window the bar asks for, with the cursor left on its track.
// The window of another bar is not the detail's.
func TestDetailScrollTo(t *testing.T) {
	t.Parallel()

	s := detailBoard(t)
	s.list.Point(0)

	cv := detailCanvas(t, s, &playback.State{}, 120, 20)

	var bar scrollbar.Zone

	for _, zone := range cv.Zones() {
		if tag, ok := zone.Tag.(scrollbar.Zone); ok {
			bar = tag
		}
	}

	require.NotNil(t, bar.ID, "the tracks overflow, so the bar shows")

	assert.True(t, s.ScrollTo(scrollbar.To{ID: bar.ID, First: 3, Visible: bar.Visible}))
	assert.Equal(t, 3, s.list.Pos.Offset)
	assert.Equal(t, 0, s.list.Pos.Cursor)

	assert.False(t, s.ScrollTo(scrollbar.To{ID: "other", First: 0, Visible: bar.Visible}))
}

// TestDetailPlayZonePlay covers the Play and Shuffle buttons' play:
//   - the items from the first.
//   - shuffle turned on first for Shuffle.
//   - a refused shuffle stopping the play.
//   - nothing to play.
func TestDetailPlayZonePlay(t *testing.T) {
	t.Parallel()

	items := queue.Of(library.DetailTracks())
	ctrl := viewmocks.NewMockPlayer(t)

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(errDetailGone).Once(),
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(errDetailGone).Once(),
	)

	assert.Nil(t, widget.Play(widget.PlayZone{Shuffle: false}, testCall(t), ctrl, items)())
	assert.Nil(t, widget.Play(widget.PlayZone{Shuffle: true}, testCall(t), ctrl, items)())

	msg, ok := widget.Play(widget.PlayZone{Shuffle: true}, testCall(t), ctrl, items)().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone, "a refused shuffle stops the play")

	msg, ok = widget.Play(widget.PlayZone{Shuffle: false}, testCall(t), ctrl, items)().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)

	assert.Nil(t, widget.Play(widget.PlayZone{Shuffle: true}, testCall(t), ctrl, []queue.Item(nil)), "nothing plays without items")
}

// TestDetailCursorZone covers the zone the menu key opens a menu at: the row of the track under the
// cursor, and none before the tracks load.
func TestDetailCursorZone(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.list.Point(3)

	assert.Equal(t, widget.RowZone{Index: 3}, s.CursorZone())

	s.list.Tracks = nil
	assert.Nil(t, s.CursorZone(), "no tracks yet")
}
