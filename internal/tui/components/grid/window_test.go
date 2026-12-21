// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestGridWindow covers the board's grid over its 1,046 albums, which make 210 card rows of five:
//   - the wheel scrolls a card row a step, within the card rows there are, and leaves the cursor.
//   - the grid's scrollbar shows the card rows from the one nearest the row it scrolls to.
//   - either one scrolls the rows' own window to the first card shown, which makes the rows load
//     around the cards in view, at any distance from the cursor.
//   - another list's scrollbar, or any scrollbar while the grid is off, is left to the caller.
//   - a key that moves the cursor shows the cursor's row again.
func TestGridWindow(t *testing.T) {
	t.Parallel()

	g := newBoardGrid()
	g.on = true
	board := boardList(t)

	g.Wheel(keymap.Down, board)
	first, _ := g.Span(fullWidth, fullHeight, board.Cursor(), library.AlbumsCount)
	assert.Equal(t, 5, first, "the second card row shows first")
	assert.Zero(t, board.Cursor())

	shown := board.Visible(g.Visible())
	assert.True(t, shown.Free, "the rows' window left the cursor with the grid's")
	assert.Equal(t, 5, shown.Offset, "and starts at the first card shown")

	g.Wheel(keymap.Up, board)
	g.Wheel(keymap.Up, board)
	assert.Zero(t, g.top, "the card rows stop at the first")

	g.Wheel("pgdown", board)
	assert.Zero(t, g.top, "only up and down scroll")

	assert.True(t, g.ScrollTo(scrollbar.To{ID: gridBar{}, First: 3*cardHeight + 5, Visible: 26}, board))
	assert.Equal(t, 3, g.top, "the nearest card row")

	assert.True(t, g.ScrollTo(scrollbar.To{ID: gridBar{}, First: 100 * cardHeight * 5, Visible: 26}, board))
	assert.Equal(t, 208, g.top, "the last two card rows show")
	assert.Equal(t, library.AlbumsCount-g.Visible(), board.Visible(g.Visible()).Offset,
		"the rows' window ends at the last card")

	assert.False(t, g.ScrollTo(scrollbar.To{ID: "another list", First: 0, Visible: 26}, board))
	assert.Equal(t, 208, g.top)

	require.True(t, g.Key(keymap.Down, board))
	assert.Equal(t, 5, board.Cursor())
	assert.Equal(t, 1, g.top, "the cursor's row shows again")
	assert.False(t, g.free)
	assert.False(t, board.Visible(g.Visible()).Free, "the rows' window shows the cursor again too")

	g.on = false
	assert.False(t, g.ScrollTo(scrollbar.To{ID: gridBar{}, First: 0, Visible: 26}, board), "the list shows")
}
