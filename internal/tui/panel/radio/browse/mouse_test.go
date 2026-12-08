// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
)

// TestBrowseZoneClicks covers the mouse over Browse:
//   - a click on a station selects it and takes the focus from the field.
//   - the wheel scrolls the list and leaves the cursor on its station.
//   - a double-click plays the station.
//   - a click on the search field puts the focus in it.
//   - a click on a picker opens its menu.
//   - the pointer over an entry of the menu puts the menu's cursor on it.
//   - a click on an entry of the menu picks it.
//   - a click on the "esc back" hint closes Browse.
func TestBrowseZoneClicks(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	found := radio.BrowseStations()
	settle(t, r.bs, r.bs.Open())

	r.bs.typing = true

	cmd, ok := r.bs.Click(foundZone{Index: 3})
	require.True(t, ok)
	settle(t, r.bs, cmd)
	assert.Equal(t, 3, r.bs.results.Cursor())
	assert.False(t, r.bs.typing)

	cmd, ok = r.bs.Scroll(foundZone{Index: 3}, keymap.Down)
	require.True(t, ok)
	settle(t, r.bs, cmd)
	assert.Equal(t, 3, r.bs.results.Cursor(), "the wheel leaves the cursor on its station")

	cmd, ok = r.bs.DoubleClick(foundZone{Index: 4})
	require.True(t, ok)
	settle(t, r.bs, cmd)
	require.Len(t, r.player.played, 1)
	assert.Equal(t, found[4].Name, r.player.played[0][0].Title)
	assert.Len(t, r.noter.Notes(), 1, "the play is noted for its click")

	_, ok = r.bs.Click(searchZone{})
	require.True(t, ok)
	assert.True(t, r.bs.Typing())

	r.dir.TagList = nil
	cmd, ok = r.bs.Click(filterZone{Picker: filters.PickTag})
	require.True(t, ok)
	settle(t, r.bs, cmd)
	assert.True(t, r.bs.Picking())

	r.bs.MenuHover(choiceZone{Index: 1})
	assert.Equal(t, 1, r.bs.filters.Menu().Cursor, "the choice under the pointer takes the cursor")

	r.bs.MenuHover(backZone{})
	assert.Equal(t, 1, r.bs.filters.Menu().Cursor, "another zone leaves the cursor there")

	settle(t, r.bs, r.bs.pick(0))
	assert.False(t, r.bs.Picking(), "any is taken")

	_, ok = r.bs.Click(backZone{})
	require.True(t, ok)
	assert.False(t, r.bs.Showing())
}

// TestBrowseZonesWhileClosed covers Browse's zones doing nothing once Browse has closed, as a
// click that arrives late does. The zones that are not Browse's are left to the caller.
func TestBrowseZonesWhileClosed(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	for _, tag := range []any{foundZone{Index: 0}, searchZone{}, filterZone{Picker: filters.PickTag}, backZone{}} {
		cmd, ok := r.bs.Click(tag)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	cmd, ok := r.bs.DoubleClick(foundZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	cmd, ok = r.bs.Scroll(foundZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, r.bs.Picking())
	assert.False(t, r.bs.Typing())

	for _, tag := range []any{nil, failMsg{err: nil}} {
		_, ok = r.bs.Click(tag)
		assert.False(t, ok)

		_, ok = r.bs.DoubleClick(tag)
		assert.False(t, ok)

		_, ok = r.bs.Scroll(tag, keymap.Down)
		assert.False(t, ok)
	}

	_, ok = r.bs.DoubleClick(searchZone{})
	assert.False(t, ok, "a double-click on the field opens nothing")
}
