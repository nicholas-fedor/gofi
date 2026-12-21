// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestKey covers the view's keys acting through its cursor:
//   - enter jumps to the playing entry the cursor opens on.
//   - a list key moves the cursor, and x removes the entry it moves to.
//   - a failed call comes back as a failure message.
//   - a key the view does not own is left to the caller.
func TestKey(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, ctrl := newTestState(t, &st)
	playing, next := st.Queue[designtest.QueuePlaying].ID, st.Queue[designtest.QueuePlaying+1].ID

	ctrl.EXPECT().Jump(mock.Anything, playing).Return(nil).Once()
	ctrl.EXPECT().Remove(mock.Anything, next).Return(errRefused).Once()

	state.Open()

	cmd, handled := state.Key(keymap.Enter, "")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, handled = state.Key(keymap.Down, "")
	assert.True(t, handled)
	assert.Nil(t, cmd)

	cmd, handled = state.Key(keymap.Remove, "")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.CallFailedMsg{Err: errRefused}, cmd())

	cmd, handled = state.Key("n", "")
	assert.False(t, handled)
	assert.Nil(t, cmd)
}

// TestKeySelect covers the keys that pick entries: t and shift and down pick them by ID, so they
// keep to their entries, x removes them in one call and drops them, J drops them, esc drops them
// and is left with none picked, and shift and up from an empty pick starts at the cursor.
func TestKeySelect(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, ctrl := newTestState(t, &st)
	state.Open()

	at := designtest.QueuePlaying
	ids := []uint64{st.Queue[at+1].ID, st.Queue[at+2].ID, st.Queue[at+3].ID}

	ctrl.EXPECT().RemoveEntries(mock.Anything, ids).Return(nil).Once()

	for _, key := range []string{keymap.Down, keymap.Select, keymap.SelectDown, keymap.SelectDown} {
		_, handled := state.Key(key, "")
		require.True(t, handled, key)
	}

	assert.Len(t, state.Picked(), 3)
	assert.Equal(t, ids, state.pickedIDs(&st))

	cmd, handled := state.Key(keymap.Remove, "")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	assert.Nil(t, state.Picked(), "the entries removed are dropped")

	state.Key(keymap.Select, "")
	ctrl.EXPECT().Move(mock.Anything, mock.Anything, 1).Return(nil).Once()

	cmd, _ = state.Key(keymap.MoveDown, "")
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	assert.Nil(t, state.Picked(), "a move drops the entries picked")

	state.Key(keymap.SelectUp, "")
	assert.Len(t, state.Picked(), 2, "the range starts at the entry the cursor leaves")

	_, handled = state.Key(keymap.Esc, "")
	assert.True(t, handled)
	assert.Nil(t, state.Picked())

	_, handled = state.Key(keymap.Esc, "")
	assert.False(t, handled)
}

// TestEntriesBetween covers the run of entries between two IDs in play order, either way. It is one
// alone where the other is no longer queued, and none where neither is.
func TestEntriesBetween(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, _ := newTestState(t, &st)
	id := func(at int) uint64 { return st.Queue[at].ID }

	assert.Equal(t, []uint64{id(2), id(3), id(4)}, state.entriesBetween(id(4), id(2)))
	assert.Equal(t, []uint64{id(5)}, state.entriesBetween(9999, id(5)))
	assert.Equal(t, []uint64{id(1)}, state.entriesBetween(id(1), 9999))
	assert.Nil(t, state.entriesBetween(9998, 9999))
}
