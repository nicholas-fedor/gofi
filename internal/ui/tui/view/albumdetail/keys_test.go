// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail/mocks"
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

// TestKeyActs covers the acting keys:
//   - enter plays the album from the cursor's track.
//   - a adds that track.
//   - A adds the whole album, typed or reported as shift+a.
func TestKeyActs(t *testing.T) {
	t.Parallel()

	items := playback.QueueOf(designtest.DetailTracks())

	// tests lists each acting key and the controller call it makes with the cursor on track 7.
	tests := []struct {
		name   string
		key    tea.KeyPressMsg
		expect func(ctrl *mocks.MockControls)
	}{
		{"enter plays from the cursor", tea.KeyPressMsg{Code: tea.KeyEnter}, func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Play(mock.Anything, items, 6).Return(nil).Once()
		}},
		{"a adds the track", keyRune('a'), func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Add(mock.Anything, items[6:7]).Return(nil).Once()
		}},
		{"A adds the album", shiftA(), func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
		}},
		{"shift+a adds the album", tea.KeyPressMsg{Code: 'a', Mod: tea.ModShift}, func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctrl := mocks.NewMockControls(t)
			tt.expect(ctrl)

			s := loaded(t, ctrl, 15)
			s.list.Pos.Cursor = 6

			cmd, ok := s.Key(tt.key.String())
			require.True(t, ok)
			require.NotNil(t, cmd)
			assert.Nil(t, cmd())
		})
	}
}

// TestKeyWaitsForTracks covers the acting keys doing nothing while the tracks load.
func TestKeyWaitsForTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, mocks.NewMockControls(t))

	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, keyRune('a'), shiftA()} {
		cmd, ok := s.Key(key.String())

		assert.True(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}
}

// TestKeyBack covers esc asking the caller to go back to the album list.
func TestKeyBack(t *testing.T) {
	t.Parallel()

	cmd, ok := loaded(t, mocks.NewMockControls(t), 15).Key(keymap.Esc)
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, detail.BackMsg{}, cmd())
	assert.Equal(t, detail.BackMsg{}, detail.Back())
}

// TestKeyMovesCursor covers the list keys moving the cursor within the tracks and scrolling to
// keep it in view.
func TestKeyMovesCursor(t *testing.T) {
	t.Parallel()

	s := loaded(t, mocks.NewMockControls(t), 4)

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
		cmd, ok := s.Key(step.key.String())

		require.True(t, ok, step.key.String())
		assert.Nil(t, cmd)
		assert.Equal(t, paging.Position{Cursor: step.cursor, Offset: step.offset}, s.list.Pos, step.key.String())
	}
}

// TestKeyPassesOtherKeys covers the keys the detail leaves to the caller: the playback, tab,
// search and quit keys.
func TestKeyPassesOtherKeys(t *testing.T) {
	t.Parallel()

	s := loaded(t, mocks.NewMockControls(t), 15)

	keys := []tea.KeyPressMsg{
		keyRune('s'), keyRune('n'), keyRune('p'), keyRune('q'), keyRune('2'), keyRune('/'),
		{Code: tea.KeySpace, Text: " "},
		{Code: tea.KeyLeft},
		{Code: tea.KeyRight},
		{Code: 'r', Mod: tea.ModCtrl},
	}

	for _, key := range keys {
		cmd, ok := s.Key(key.String())

		assert.False(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}

	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0}, s.list.Pos)
}
