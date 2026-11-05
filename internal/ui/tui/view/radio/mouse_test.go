// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestRadioClicks covers the mouse on the view's zones:
//   - a click selects a station.
//   - the wheel moves the cursor.
//   - a double-click plays a station.
//   - a button does what its key does.
//   - the zones that are not the view's are left to the caller.
func TestRadioClicks(t *testing.T) {
	t.Parallel()

	player := &fakePlayer{}
	s := radioWith(t, player, 27)

	cmd, ok := s.Click(RowZone{Index: 2})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.pos.Cursor)

	cmd, ok = s.Scroll(RowZone{Index: 2}, keymap.Up)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, s.pos.Cursor)

	cmd, ok = s.DoubleClick(RowZone{Index: 0})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	require.Len(t, player.played, 1)
	assert.Equal(t, "SomaFM · Groove Salad", player.played[0][0].Title)

	cmd, ok = s.Click(ButtonZone{Key: keymap.Browse})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, BrowseAskMsg{}, cmd(), "a button does what its key does")

	_, ok = s.DoubleClick(ButtonZone{Key: keymap.Browse})
	assert.False(t, ok, "a double-click on a button opens nothing more")

	_, ok = s.Scroll(ButtonZone{Key: keymap.Browse}, keymap.Down)
	assert.False(t, ok)

	for _, tag := range []any{nil, failMsg{err: nil}} {
		_, ok = s.Click(tag)
		assert.False(t, ok)

		_, ok = s.DoubleClick(tag)
		assert.False(t, ok)

		_, ok = s.Scroll(tag, keymap.Down)
		assert.False(t, ok)
	}
}
