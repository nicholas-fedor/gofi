// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestKeysDriveTheController covers the keys that call the controller:
//   - enter jumps to the entry under the cursor.
//   - x removes it.
//   - J and K and the shifted arrows move it.
//   - c clears the queue.
//   - S shuffles the entries up next.
//
// The shifted letters come as a terminal that reports the shift key names them.
func TestKeysDriveTheController(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestState(t)
	st := designtest.QueueState()

	openAt(state, &st)
	state.move(&st, "down")
	state.move(&st, "down")

	keys := []string{keymap.Enter, "x", "J", "K", "shift+down", "shift+up", "shift+j", "shift+k", "c", "S", "shift+s"}

	for _, key := range keys {
		cmd, handled := keyAt(state, key, &st)

		require.True(t, handled, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}

	blackMilk := st.Queue[designtest.QueueCursor].ID
	moves := make([]moveCall, 0, 6)

	for range 3 {
		moves = append(moves, moveCall{id: blackMilk, offset: 1}, moveCall{id: blackMilk, offset: -1})
	}

	assert.Equal(t, []uint64{blackMilk}, ctrl.jumps)
	assert.Equal(t, []uint64{blackMilk}, ctrl.removes)
	assert.Equal(t, moves, ctrl.moves)
	assert.Equal(t, 1, ctrl.clears)
	assert.Equal(t, 2, ctrl.reshuffles)
}

// TestKeysReportFailures covers a failed controller call coming back as a failure message.
func TestKeysReportFailures(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestState(t)
	ctrl.err = errRefused
	st := designtest.QueueState()

	msg, handled := runKey(t, state, &st, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.True(t, handled)
	assert.Equal(t, failMsg{err: errRefused}, msg)
}

// TestKeysLeaveOthers covers the keys the Queue view does not own passing through to the
// caller untouched, including the global playback keys.
func TestKeysLeaveOthers(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestState(t)
	st := designtest.QueueState()

	openAt(state, &st)

	for _, key := range []string{"s", "n", "p", "r", "q", "a", "/", "shift+left", "ctrl+r"} {
		cmd, handled := keyAt(state, key, &st)

		assert.False(t, handled, key)
		assert.Nil(t, cmd, key)
	}

	assert.Equal(t, designtest.QueuePlaying, state.Position(&st))
	assert.Empty(t, ctrl.jumps)
	assert.Empty(t, ctrl.removes)
	assert.Empty(t, ctrl.moves)
	assert.Zero(t, ctrl.clears)
	assert.Zero(t, ctrl.reshuffles)
}

// TestListKeys covers the list keys moving the cursor through the queue and scrolling to
// keep it in view.
func TestListKeys(t *testing.T) {
	t.Parallel()

	state, _ := newTestState(t)
	st := designtest.QueueState()

	openAt(state, &st)

	// steps lists each key with the cursor and scroll position after it.
	steps := []struct {
		key    tea.KeyPressMsg
		cursor int
		offset int
	}{
		{tea.KeyPressMsg{Code: tea.KeyDown}, 6, 2},
		{keyRune('j'), 7, 2},
		{keyRune('G'), 17, 12},
		{tea.KeyPressMsg{Code: tea.KeyPgUp}, 11, 11},
		{keyRune('k'), 10, 10},
		{tea.KeyPressMsg{Code: tea.KeyUp}, 9, 9},
		{keyRune('g'), 0, 0},
		{tea.KeyPressMsg{Code: tea.KeyPgDown}, 6, 1},
	}

	for _, step := range steps {
		msg, handled := runKey(t, state, &st, step.key)

		require.True(t, handled, step.key.String())
		assert.Nil(t, msg, step.key.String())
		assert.Equal(t, step.cursor, state.Position(&st), step.key.String())
		assert.Equal(t, step.offset, state.offset, step.key.String())
	}
}
