// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/ui/tui/view/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// keyRune builds the key press of a printable key, with its text.
func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// shiftA is the key press of A as a terminal reports it, with the shift modifier and the text.
func shiftA() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: 'a', ShiftedCode: 'A', Mod: tea.ModShift, Text: "A"}
}

// TestDetailKeyActs covers the acting keys:
//   - enter plays the album from the cursor's track.
//   - a adds that track.
//   - A adds the whole album, typed or reported as shift+a.
func TestDetailKeyActs(t *testing.T) {
	t.Parallel()

	items := playback.QueueOf(designtest.DetailTracks())

	// tests lists each acting key and the controller call it makes with the cursor on track 7.
	tests := []struct {
		name   string
		key    tea.KeyPressMsg
		expect func(ctrl *viewmocks.MockPlayer)
	}{
		{"enter plays from the cursor", tea.KeyPressMsg{Code: tea.KeyEnter}, func(ctrl *viewmocks.MockPlayer) {
			ctrl.EXPECT().Play(mock.Anything, items, 6).Return(nil).Once()
		}},
		{"a adds the track", keyRune('a'), func(ctrl *viewmocks.MockPlayer) {
			ctrl.EXPECT().Add(mock.Anything, items[6:7]).Return(nil).Once()
		}},
		{"A adds the album", shiftA(), func(ctrl *viewmocks.MockPlayer) {
			ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
		}},
		{"shift+a adds the album", tea.KeyPressMsg{Code: 'a', Mod: tea.ModShift}, func(ctrl *viewmocks.MockPlayer) {
			ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctrl := viewmocks.NewMockPlayer(t)
			tt.expect(ctrl)

			s := loadedDetail(t, ctrl, 15)
			s.detail.list.Pos.Cursor = 6

			cmd, ok := s.Key(tt.key.String(), "")
			require.True(t, ok)
			require.NotNil(t, cmd)
			assert.Nil(t, cmd())
		})
	}
}

// TestDetailKeyWaitsForTracks covers the acting keys doing nothing while the tracks load.
func TestDetailKeyWaitsForTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, keyRune('a'), shiftA()} {
		cmd, ok := s.Key(key.String(), "")

		assert.True(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}
}

// TestDetailKeyBack covers esc closing the detail, which shows the album list again, and [ and ]
// asking for another source from the detail.
func TestDetailKeyBack(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	cmd, ok := s.Key(keymap.NextSource, "")
	require.True(t, ok)
	assert.Equal(t, view.ActivateSourceMsg{Key: "", Step: 1}, cmd())

	cmd, ok = s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Nil(t, cmd)

	_, open := s.Detail()
	assert.False(t, open)
}

// TestDetailKeyMovesCursor covers the list keys moving the cursor within the tracks and scrolling to
// keep it in view.
func TestDetailKeyMovesCursor(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 4)

	// steps lists each key in turn and where the cursor and the first visible track end up.
	steps := []struct {
		key    tea.KeyPressMsg
		cursor int
		offset int
	}{
		{keyRune('j'), 1, 0},
		{tea.KeyPressMsg{Code: tea.KeyDown}, 2, 0},
		{tea.KeyPressMsg{Code: tea.KeyPgDown}, 6, 3},
		{keyRune('G'), 10, 7},
		{tea.KeyPressMsg{Code: tea.KeyDown}, 10, 7},
		{keyRune('k'), 9, 7},
		{tea.KeyPressMsg{Code: tea.KeyPgUp}, 5, 5},
		{keyRune('g'), 0, 0},
		{tea.KeyPressMsg{Code: tea.KeyUp}, 0, 0},
	}

	for _, step := range steps {
		cmd, ok := s.Key(step.key.String(), "")

		require.True(t, ok, step.key.String())
		assert.Nil(t, cmd)
		assert.Equal(t, paging.Position{Cursor: step.cursor, Offset: step.offset}, s.detail.list.Pos, step.key.String())
	}
}

// TestDetailKeyPassesOtherKeys covers the keys the detail leaves to the caller: the playback, tab,
// search and quit keys.
func TestDetailKeyPassesOtherKeys(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	keys := []tea.KeyPressMsg{
		keyRune('s'), keyRune('n'), keyRune('p'), keyRune('q'), keyRune('2'), keyRune('/'),
		{Code: tea.KeySpace, Text: " "},
		{Code: tea.KeyLeft},
		{Code: tea.KeyRight},
		{Code: 'r', Mod: tea.ModCtrl},
	}

	for _, key := range keys {
		cmd, ok := s.Key(key.String(), "")

		assert.False(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}

	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0}, s.detail.list.Pos)
}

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

	cmd, ok := s.Click(detail.RowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.detail.list.Pos.Cursor)

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	for _, zone := range []any{detail.PlayZone{Shuffle: false}, detail.PlayZone{Shuffle: true}, detail.AddZone{}} {
		cmd, ok = s.Click(zone)
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.Nil(t, cmd())
	}

	cmd, ok = s.Click(detail.BackZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)

	_, open := s.Detail()
	assert.False(t, open, "the back hint closes the detail")

	cmd, ok = s.Click("other")
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestDetailClickBeforeTracks covers the buttons doing nothing while the tracks have not loaded.
func TestDetailClickBeforeTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	for _, zone := range []any{detail.PlayZone{Shuffle: false}, detail.PlayZone{Shuffle: true}, detail.AddZone{}} {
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

	cmd, ok := s.DoubleClick(detail.RowZone{Index: 1})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	assert.Equal(t, 1, s.detail.list.Pos.Cursor)

	_, ok = s.DoubleClick(detail.AddZone{})
	assert.False(t, ok)
}

// TestDetailScroll covers the wheel over a track moving the cursor, and the wheel elsewhere.
func TestDetailScroll(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	cmd, ok := s.Scroll(detail.RowZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, s.detail.list.Pos.Cursor)

	_, ok = s.Scroll(detail.BackZone{}, keymap.Down)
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

	assert.Nil(t, detail.Play(detail.PlayZone{Shuffle: false}, testCall(t), ctrl, items)())
	assert.Nil(t, detail.Play(detail.PlayZone{Shuffle: true}, testCall(t), ctrl, items)())

	msg, ok := detail.Play(detail.PlayZone{Shuffle: true}, testCall(t), ctrl, items)().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone, "a refused shuffle stops the play")

	msg, ok = detail.Play(detail.PlayZone{Shuffle: false}, testCall(t), ctrl, items)().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)

	assert.Nil(t, detail.Play(detail.PlayZone{Shuffle: true}, testCall(t), ctrl, []playback.Item(nil)), "nothing plays without items")
}
