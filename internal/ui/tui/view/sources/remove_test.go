// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestSourcesRemoveDialog covers the remove dialog:
//   - x opens it on a server but not on the local files.
//   - it takes every key but ctrl+c.
//   - n and esc close it without removing.
func TestSourcesRemoveDialog(t *testing.T) {
	t.Parallel()

	s, _, admin, _ := newTestState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))

	_, ok := s.Key(keymap.Remove, "")
	require.True(t, ok)
	assert.False(t, s.Removing(), "the local files cannot be removed")

	for _, closer := range []string{keymap.Cancel, keymap.Esc} {
		s.cursor = 2

		_, ok = s.Key(keymap.Remove, "")
		require.True(t, ok)
		require.Equal(t, designtest.ServerKey, s.removing)
		assert.True(t, s.Removing())

		for _, key := range []string{"j", "t", "i", "q"} {
			cmd, taken := s.Key(key, "")
			assert.True(t, taken, "the dialog takes %s", key)
			assert.Nil(t, cmd)
		}

		assert.Equal(t, 2, s.cursor, "the cards wait for the dialog")

		cmd, taken := s.Key(keymap.Quit, "")
		assert.False(t, taken, "ctrl+c still quits")
		assert.Nil(t, cmd)

		cmd, taken = s.Key(closer, "")
		assert.True(t, taken)
		assert.Nil(t, cmd)
		assert.Empty(t, s.removing)
	}

	assert.Empty(t, admin.Removed)

	var none *State

	assert.False(t, none.Removing(), "a view not built yet shows no dialog")
}

// TestHolds covers the zones the remove dialog keeps the clicks for: its box and its buttons,
// and no other.
func TestHolds(t *testing.T) {
	t.Parallel()

	assert.True(t, Holds(dialog.BoxZone{}))
	assert.True(t, Holds(RemoveZone{Confirm: true}))
	assert.False(t, Holds(CardZone{Index: 0}))
	assert.False(t, Holds(nil))
}
