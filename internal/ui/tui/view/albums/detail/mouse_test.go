// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	viewmocks "github.com/nicholas-fedor/gofi/internal/ui/tui/view/mocks"
	widget "github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// TestDetailClick covers these clicks:
//   - a click on a row selects its track.
//   - Play plays the album from its first track.
//   - Shuffle turns shuffle on and then does the same.
//   - Add to queue adds the album.
//   - the back hint asks to go back.
//   - a zone of no detail is left alone.
func TestDetailClick(t *testing.T) {
	t.Parallel()

	items := playback.QueueOf(designtest.DetailTracks())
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
	ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	s := loadedDetail(t, ctrl, 15)

	cmd, ok := s.DoubleClick(widget.RowZone{Index: 1})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	assert.Equal(t, 1, s.list.Pos.Cursor)

	_, ok = s.DoubleClick(widget.AddZone{})
	assert.False(t, ok)
}

// TestDetailScroll covers the wheel over a track moving the cursor, and the wheel elsewhere.
func TestDetailScroll(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	cmd, ok := s.Scroll(widget.RowZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, s.list.Pos.Cursor)

	_, ok = s.Scroll(widget.BackZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestDetailPlayZonePlay covers the Play and Shuffle buttons' play:
//   - the items from the first.
//   - shuffle turned on first for Shuffle.
//   - a refused shuffle stopping the play.
//   - nothing to play.
func TestDetailPlayZonePlay(t *testing.T) {
	t.Parallel()

	items := playback.QueueOf(designtest.DetailTracks())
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

	assert.Nil(t, widget.Play(widget.PlayZone{Shuffle: true}, testCall(t), ctrl, []playback.Item(nil)), "nothing plays without items")
}
