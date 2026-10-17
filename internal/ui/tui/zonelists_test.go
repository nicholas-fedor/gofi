// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestGridCardZones covers the cards of the Albums grid at both layouts: a click selects a card,
// a double-click opens its album, and the wheel moves a card row.
func TestGridCardZones(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		r.clickText(t, "▦ Grid", 0)

		col, row := r.cellOf(t, "Moon Safari", 0)
		r.click(t, col, row-albumCardTitleRow+1)
		assert.Equal(t, 2, r.m.view.shelf.albumList.Cursor, "a click on the art selects, %dx%d", size[0], size[1])

		r.wheel(t, col, row, tea.MouseWheelDown)
		assert.Equal(t, 2+r.m.view.shelf.grid.size.cols, r.m.view.shelf.albumList.Cursor, "the wheel moves a card row")

		col, row = r.cellOfTag(t, gridCardZone{index: r.m.view.shelf.albumList.Cursor})
		r.wheel(t, col, row, tea.MouseWheelUp)
		assert.Equal(t, 2, r.m.view.shelf.albumList.Cursor)

		col, row = r.cellOf(t, "Dummy", 0)
		r.doubleClick(t, col, row)
		require.NotNil(t, r.m.view.shelf.detail)
		assert.Equal(t, "Dummy", r.m.view.shelf.detail.album.Title)
	}
}

// TestDetailRowZones covers the tracks of the album detail: a click selects a track, the wheel
// moves the cursor, and a double-click plays the album from the track.
func TestDetailRowZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Mezzanine", 0)

	r.doubleClick(t, col, row)
	require.NotNil(t, r.m.view.shelf.detail)

	r.clickText(t, "Teardrop", 0)
	assert.Equal(t, 2, r.m.view.shelf.detail.pos.Cursor)

	col, row = r.cellOf(t, "Teardrop", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, 3, r.m.view.shelf.detail.pos.Cursor)

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	col, row = r.cellOf(t, "Risingson", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, 1, r.m.view.shelf.detail.pos.Cursor)
}
