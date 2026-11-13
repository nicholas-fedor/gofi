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
