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
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestClick covers a click on a row selecting its track, keeping the rows that show where they
// are. A click on a zone that is not the view's is left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	cmd, ok := state.Click(rowZone{Index: 7})
	require.True(t, ok)
	landTrackPages(t, state, cmd)
	assert.Equal(t, 7, state.list.Cursor())
	assert.Equal(t, 0, state.list.Position().Offset)

	cmd, ok = state.Click(struct{}{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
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

// TestScroll covers the wheel over a row moving the cursor, as the arrow keys do. The wheel over
// a zone that is not the view's is left to the caller.
func TestScroll(t *testing.T) {
	t.Parallel()

	state, _, _ := shownTracks(t, 250, 250)

	cmd, ok := state.Scroll(rowZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	landTrackPages(t, state, cmd)
	assert.Equal(t, 1, state.list.Cursor())

	_, ok = state.Scroll(struct{}{}, keymap.Up)
	assert.False(t, ok)
	assert.Equal(t, 1, state.list.Cursor())
}

// runCommands runs cmd and the commands of every batch it delivers, and returns the messages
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
