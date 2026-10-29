// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
)

// TestClick covers clicks on the view's zones:
//   - a click on a row or a card selects its album.
//   - a click on a button shows the list or the grid, and changes nothing on the one that shows.
//   - a click on a column's title lists the albums in its order.
//   - a zone of no view's is left alone.
func TestClick(t *testing.T) {
	t.Parallel()

	s, lineup := boardState(t)

	cmd, ok := s.Click(RowZone{Index: 5})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, 5, s.Cursor())

	cmd, ok = s.Click(ToggleZone{Grid: false})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, s.GridOn(), "the list shows already")

	_, ok = s.Click(ToggleZone{Grid: true})
	require.True(t, ok)
	assert.True(t, s.GridOn())

	cmd, ok = s.Click(CardZone{Index: 8})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, 8, s.Cursor())

	cmd, ok = s.Click(ColumnZone{Order: media.SortName})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, media.SortName, s.Order())
	assert.Equal(t, uint64(2), lineup.gen)

	cmd, ok = s.Click("other")
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestDoubleClick covers a double-click on a row or a card selecting its album and asking to open
// its album detail, and a zone that opens nothing.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	for _, zone := range []any{RowZone{Index: 1}, CardZone{Index: 1}} {
		s, _ := boardState(t)

		cmd, ok := s.DoubleClick(zone)
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.Equal(t, 1, s.Cursor())

		var opened []OpenMsg

		for _, msg := range settle(t, s, cmd) {
			if open, isOpen := msg.(OpenMsg); isOpen {
				opened = append(opened, open)
			}
		}

		assert.Equal(t, []OpenMsg{{Album: designtest.BoardAlbums()[1]}}, opened)
	}

	s, _ := boardState(t)

	_, ok := s.DoubleClick(ToggleZone{Grid: true})
	assert.False(t, ok)
}

// TestScroll covers the wheel over a row moving the cursor as the arrow keys do. Over a card it
// moves the cursor a card row. Elsewhere it does nothing.
func TestScroll(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	cmd, ok := s.Scroll(RowZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, designtest.AlbumsCursor+1, s.Cursor())

	showGrid(s, fullWidth, fullHeight)

	cmd, ok = s.Scroll(CardZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	settle(t, s, cmd)
	cols, _ := s.grid.Size()
	assert.Equal(t, designtest.AlbumsCursor+1+cols, s.Cursor())

	_, ok = s.Scroll(ColumnZone{Order: media.SortName}, keymap.Down)
	assert.False(t, ok)
}

// TestColumnOrder covers the columns that name an order and the ones that name none.
func TestColumnOrder(t *testing.T) {
	t.Parallel()

	for cell, want := range map[int]media.AlbumSort{
		grid.CellTitle: media.SortName, grid.CellArtist: media.SortArtist, grid.CellYear: media.SortYear, cellAdded: media.SortAdded,
	} {
		order, ok := columnOrder(cell)

		assert.True(t, ok)
		assert.Equal(t, want, order)
	}

	_, ok := columnOrder(3)
	assert.False(t, ok, "the length names no order")
}
