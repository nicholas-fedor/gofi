// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestPickersMouse covers the pointer.
//
// A click on a picker opens its menu. While a menu shows, the wheel over it moves its cursor and
// does nothing elsewhere, a click on an entry chooses it, one on the box does nothing, and one
// elsewhere closes the menu. With no menu showing, the wheel is left to the tab.
func TestPickersMouse(t *testing.T) {
	t.Parallel()

	pickers, sorted := testPickers()

	_, took := pickers.Scroll(BoxZone{}, keymap.Down)
	assert.False(t, took)

	_, took = pickers.Click("row")
	assert.False(t, took, "a zone of the tab's")

	_, took = pickers.Click(pickerZone{Menu: sortPicker})
	require.True(t, took)
	assert.Equal(t, sortPicker, pickers.bar.showing())

	_, took = pickers.Scroll(itemZone{Menu: sortPicker, Index: 0}, keymap.Up)
	assert.True(t, took)
	assert.Equal(t, 0, pickers.bar.cursor)

	_, took = pickers.Scroll("row", keymap.Down)
	assert.True(t, took)
	assert.Equal(t, 0, pickers.bar.cursor)

	cmd, took := pickers.Click(BoxZone{})
	assert.True(t, took)
	assert.Nil(t, cmd)

	cmd, _ = pickers.Click(itemZone{Menu: sortPicker, Index: 1})
	assert.Equal(t, sortedMsg{at: 1}, cmd())
	assert.Equal(t, []int{1}, *sorted)

	_, _ = pickers.Click(pickerZone{Menu: sourcePicker})
	assert.Nil(t, pickers.menuClick(itemZone{Menu: sourcePicker, Index: 5}), "no entry there")

	_, _ = pickers.Click(pickerZone{Menu: sourcePicker})
	_, took = pickers.Click("row")
	assert.True(t, took)
	assert.False(t, pickers.Menu())

	_, _ = pickers.Click(pickerZone{Menu: sourcePicker})
	pickers.Close()
	assert.False(t, pickers.Menu())
}

// TestPickersHover covers the pointer over an open menu, whose entry under it takes the cursor. An
// entry of the other picker's menu, a place the menu has no entry at, any other zone, and a closed
// menu leave the cursor where it is.
func TestPickersHover(t *testing.T) {
	t.Parallel()

	pickers, _ := testPickers()

	pickers.Hover(itemZone{Menu: sortPicker, Index: 1})
	assert.Equal(t, 0, pickers.bar.cursor, "no menu shows")

	_, _ = pickers.Click(pickerZone{Menu: sortPicker})
	pickers.bar.point(0)

	pickers.Hover(itemZone{Menu: sortPicker, Index: 1})
	assert.Equal(t, 1, pickers.bar.cursor)

	for _, tag := range []any{
		itemZone{Menu: sourcePicker, Index: 0}, itemZone{Menu: sortPicker, Index: 99}, BoxZone{}, "row", nil,
	} {
		pickers.Hover(tag)
		assert.Equal(t, 1, pickers.bar.cursor, "%v", tag)
	}
}
