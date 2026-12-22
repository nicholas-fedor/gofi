// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// keyRune builds the key press of a printable key, with its text.
//
// Parameters:
//   - r: the character.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// shiftA is the key press of A as a terminal reports it, with the shift modifier and the text.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
func shiftA() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: 'a', ShiftedCode: 'A', Mod: tea.ModShift, Text: "A"}
}

// TestDetailKeyActs covers the acting keys:
//   - enter plays the album from the cursor's track.
//   - a adds that track.
//   - A adds the whole album, typed or reported as shift+a.
func TestDetailKeyActs(t *testing.T) {
	t.Parallel()

	items := queue.Of(library.DetailTracks())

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
			s.list.Pos.Cursor = 6

			cmd, ok := s.Key(tt.key.String())
			require.True(t, ok)
			require.NotNil(t, cmd)
			assert.Nil(t, cmd())
		})
	}
}

// TestDetailKeySelect covers the keys on the tracks the user picked. t and shift and down pick
// them, and enter plays them alone. a and Play next queue them. esc drops them before it closes the
// detail, and the shared keys read them.
func TestDetailKeySelect(t *testing.T) {
	t.Parallel()

	items := queue.Of(library.DetailTracks())
	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Play(mock.Anything, items[1:3], 0).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, items[1:3]).Return(nil).Once()
	ctrl.EXPECT().PlayNext(mock.Anything, items[1:3]).Return(nil).Once()

	s := loadedDetail(t, ctrl, 15)
	s.list.Pos.Cursor = 1

	for _, key := range []string{keymap.Select, keymap.SelectDown} {
		cmd, ok := s.Key(key)
		require.True(t, ok, key)
		assert.Nil(t, cmd, key)
	}

	assert.Len(t, s.Picked(), 2)

	for _, key := range []string{keymap.Enter, keymap.Add} {
		cmd, ok := s.Key(key)
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.Nil(t, cmd())
	}

	next := s.EnqueueTrack(view.PlayNext)
	require.NotNil(t, next)
	assert.Nil(t, next())

	_, ok := s.Key(keymap.Esc)
	require.True(t, ok)
	assert.Nil(t, s.Picked())

	_, open := s.Album()
	assert.True(t, open, "the first esc drops the tracks picked, not the detail")
}

// TestDetailKeyWaitsForTracks covers the acting keys doing nothing while the tracks load.
func TestDetailKeyWaitsForTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, keyRune('a'), shiftA()} {
		cmd, ok := s.Key(key.String())

		assert.True(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}
}

// TestDetailKeyBack covers esc closing the detail, which shows the album list again, and ] left to
// the Albums view, which switches the source.
func TestDetailKeyBack(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)

	_, ok := s.Key(keymap.NextSource)
	assert.False(t, ok, "the Albums view switches the source")

	cmd, ok := s.Key(keymap.Esc)
	require.True(t, ok)
	assert.Nil(t, cmd)

	_, open := s.Album()
	assert.False(t, open)
}

// TestDetailKeyMovesCursor covers the list keys moving the cursor within the tracks and scrolling to
// keep it in view.
func TestDetailKeyMovesCursor(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 4)

	// steps lists the keys in the order pressed, each with where the cursor and the first visible
	// track end up.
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
		assert.Equal(t, paging.Position{Cursor: step.cursor, Offset: step.offset, Free: false}, s.list.Pos, step.key.String())
	}
}

// TestDetailKeyPassesOtherKeys covers the keys the detail leaves to the caller, which are the
// playback, tab, search, and quit keys.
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
		cmd, ok := s.Key(key.String())

		assert.False(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}

	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0, Free: false}, s.list.Pos)
}
