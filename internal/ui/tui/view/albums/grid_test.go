// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// boardGrid is the shape of the grid on the 120x36 board: five cards across and two rows down.
var boardGrid = gridSize{cols: 5, rows: 2}

// newBoardGrid returns a grid shaped like the board's.
func newBoardGrid() *Grid {
	grid := NewGrid()
	grid.size = boardGrid

	return &grid
}

// TestGridSizeOf covers the cards that fit the main panel at each design size: one row of four
// in the compact layout's 80x24 panel, two rows of five in the full layout's 120x36 panel, as
// the board shows, and three rows of seven beside the Up next panel at 200x50. A panel too
// small for a card still holds one.
func TestGridSizeOf(t *testing.T) {
	t.Parallel()

	// tests pair a main panel with the cards that fit it.
	tests := []struct {
		// name names the case.
		name string
		// width and height are the panel's size, border included.
		width, height int
		// want is the shape of the grid.
		want gridSize
	}{
		{"compact 80x24", compactWidth, compactHeight, gridSize{cols: 4, rows: 1}},
		{"full 120x36", fullWidth, fullHeight, boardGrid},
		{"wide 200x50", 136, 43, gridSize{cols: 7, rows: 3}},
		{"too small", 10, 5, gridSize{cols: 1, rows: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, gridSizeOf(tt.width, tt.height))

			grid := NewGrid()
			grid.Fit(tt.width, tt.height)
			assert.Equal(t, tt.want.cols*tt.want.rows, grid.Visible())
			assert.Equal(t, tt.want.cols, grid.Columns())
		})
	}
}

// TestGridMoved covers each movement key on the board's grid of five by two: across in reading
// order with a wrap between rows, down and up within the column, by a page of rows, to either
// end, and staying put on the edges. A short last row takes the cursor to the last album.
func TestGridMoved(t *testing.T) {
	t.Parallel()

	// tests list a cursor, a listing's length and a key with where the cursor goes.
	tests := []struct {
		// name names the case.
		name string
		// key is the key pressed.
		key string
		// cursor is where the cursor starts.
		cursor int
		// count is how many albums the listing holds.
		count int
		// want is where the cursor goes.
		want int
		// moves reports whether the key is a movement key.
		moves bool
	}{
		{"right", "right", 2, designtest.AlbumsCount, 3, true},
		{"l wraps to the next row", "l", 4, designtest.AlbumsCount, 5, true},
		{"left wraps to the row before", "left", 5, designtest.AlbumsCount, 4, true},
		{"h stays on the first album", "h", 0, designtest.AlbumsCount, 0, true},
		{"right stays on the last album", "right", 22, 23, 22, true},
		{"down keeps the column", "down", 2, designtest.AlbumsCount, 7, true},
		{"k keeps the column", "k", 7, designtest.AlbumsCount, 2, true},
		{"up stays on the first row", "up", 2, designtest.AlbumsCount, 2, true},
		{"j stays on the last row", "j", 21, 23, 21, true},
		{"down to a short last row", "down", 19, 23, 22, true},
		{"page down", "pgdown", 2, designtest.AlbumsCount, 12, true},
		{"page down stops on the last row", "pgdown", 17, 23, 22, true},
		{"page up", "pgup", 12, designtest.AlbumsCount, 2, true},
		{"page up stops on the first row", "pgup", 7, designtest.AlbumsCount, 2, true},
		{"g", "g", 12, designtest.AlbumsCount, 0, true},
		{"home", "home", 12, designtest.AlbumsCount, 0, true},
		{"G", "G", 12, designtest.AlbumsCount, designtest.AlbumsCount - 1, true},
		{"end", "end", 12, designtest.AlbumsCount, designtest.AlbumsCount - 1, true},
		{"empty listing", "down", 0, 0, 0, true},
		{"other keys do not move", "x", 7, designtest.AlbumsCount, 7, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, moves := gridMoved(tt.cursor, tt.count, boardGrid, tt.key)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.moves, moves)
		})
	}
}

// TestAlbumGridToggle covers v showing the grid with the list's cursor kept and the pages its
// cards show asked for, and v again going back to the list with nothing asked for.
func TestAlbumGridToggle(t *testing.T) {
	t.Parallel()

	grid := newBoardGrid()
	win := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	pos := paging.Position{Cursor: 0, Offset: 0}

	pages, ok := grid.Key(ViewToggleKey, win, &pos)
	require.True(t, ok)
	assert.True(t, grid.On())
	assert.Equal(t, []int{0}, pages)

	pages, ok = grid.Key(ViewToggleKey, win, &pos)
	require.True(t, ok)
	assert.False(t, grid.On())
	assert.Empty(t, pages, "going back to the list asks for nothing")

	pos.Cursor = 12
	grid.top = 0

	_, ok = grid.Key(ViewToggleKey, boardWindow(), &pos)
	require.True(t, ok)
	assert.Equal(t, 12, pos.Cursor, "the grid opens on the list's album")
	assert.Equal(t, 1, grid.top, "the grid opens scrolled to the cursor's row")
}

// TestAlbumGridKeysLeftToTheList covers the grid leaving every key but v to the list while it
// is off, and leaving enter, a and the list's other keys to the list while it shows, so they act
// on the shared cursor as the list's keys do.
func TestAlbumGridKeysLeftToTheList(t *testing.T) {
	t.Parallel()

	// tests list a key press, whether the grid shows, and whether it handles the key.
	tests := []struct {
		// name names the case.
		name string
		// key is the key press, as [tea.KeyPressMsg.String] names it.
		key string
		// on reports whether the grid shows.
		on bool
		// handled reports whether the grid handles the key.
		handled bool
	}{
		{"down in the list", keymap.Down, false, false},
		{"right in the list", "right", false, false},
		{"enter", keymap.Enter, true, false},
		{"a", "a", true, false},
		{"esc", keymap.Esc, true, false},
		{"source keys", "]", true, false},
		{"tab keys", "1", true, false},
		{"shift right seeks", "shift+right", true, false},
		{"right moves", "right", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			grid := newBoardGrid()
			grid.on = tt.on
			pos := paging.Position{Cursor: 2, Offset: 0}

			pages, ok := grid.Key(tt.key, boardWindow(), &pos)

			assert.Equal(t, tt.handled, ok)
			assert.Empty(t, pages, "the loaded first page needs no fetch")

			if !tt.handled {
				assert.Equal(t, 2, pos.Cursor, "a key left to the list does not move the cursor")
			}
		})
	}
}

// TestAlbumGridScrolls covers the cursor moving the grid's first row only as far as keeps the
// cursor's row in view, from the rows the grid last drew.
func TestAlbumGridScrolls(t *testing.T) {
	t.Parallel()

	grid := newBoardGrid()
	grid.on = true
	win := boardWindow()
	pos := paging.Position{Cursor: 7, Offset: 0}

	// steps list each key press with the cursor and first row it leaves.
	steps := []struct {
		// key is the key press.
		key string
		// cursor is the cursor after it.
		cursor int
		// top is the first visible card row after it.
		top int
	}{
		{keymap.Down, 12, 1},
		{keymap.Down, 17, 2},
		{keymap.Up, 12, 2},
		{"left", 11, 2},
		{keymap.Up, 6, 1},
		{"pgdown", 16, 2},
		{"g", 0, 0},
	}

	for _, step := range steps {
		_, ok := grid.Key(step.key, win, &pos)
		require.True(t, ok)
		assert.Equal(t, step.cursor, pos.Cursor, "cursor after %s", step.key)
		assert.Equal(t, step.top, grid.top, "first row after %s", step.key)
	}

	pos.Cursor, grid.top = 0, 40

	_, ok := grid.Key(keymap.Down, win, &pos)
	require.True(t, ok)
	assert.Equal(t, 0, grid.top, "a first row the cursor left behind starts where the grid drew it")
}

// TestAlbumGridPrefetch covers a move asking for the pages around the cursor that are neither
// loaded nor in flight, including every page a card in view comes from, and the next move
// asking only for the pages not asked for yet.
func TestAlbumGridPrefetch(t *testing.T) {
	t.Parallel()

	// pageSize is small enough that the cards in view come from two pages.
	const pageSize = 5

	grid := newBoardGrid()
	grid.on = true
	win := paging.NewWindow[sources.Album](pageSize)
	deliver(win, 0, sources.Page[sources.Album]{Items: designtest.BoardAlbums()[:pageSize], Total: designtest.AlbumsCount})

	pos := paging.Position{Cursor: 0, Offset: 0}

	pages, ok := grid.Key("G", win, &pos)
	require.True(t, ok)
	require.NotEmpty(t, pages)

	first := grid.top * boardGrid.cols
	for card := first; card < min(first+grid.Visible(), designtest.AlbumsCount); card++ {
		assert.Contains(t, pages, card/pageSize, "the page of card %d is asked for", card)
	}

	pages, ok = grid.Key("k", win, &pos)
	require.True(t, ok)
	assert.Equal(t, []int{196}, pages, "pages in flight are not asked for again")
}

// TestGridSpan covers the cards a panel shows: from the first card of the card row the grid
// scrolled to, while it keeps the cursor's row in view, and from the cursor's row once the grid
// left it behind.
func TestGridSpan(t *testing.T) {
	t.Parallel()

	grid := newBoardGrid()

	first, cards := grid.Span(fullWidth, fullHeight, 2, designtest.AlbumsCount)
	assert.Equal(t, 0, first)
	assert.Equal(t, 10, cards)

	grid.top = 3

	first, _ = grid.Span(fullWidth, fullHeight, 2, designtest.AlbumsCount)
	assert.Equal(t, 0, first, "the cursor's row shows")

	first, _ = grid.Span(fullWidth, fullHeight, 17, designtest.AlbumsCount)
	assert.Equal(t, 15, first, "the grid keeps its first row while the cursor's row shows")

	grid.Rewind()
	assert.Zero(t, grid.top)
}

// TestGridPoint covers a click on a card moving the cursor to it, keeping the rows in view where
// they are, and asking for the pages around it.
func TestGridPoint(t *testing.T) {
	t.Parallel()

	grid := newBoardGrid()
	win := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	pos := paging.Position{Cursor: 0, Offset: 0}

	pages := grid.Point(win, &pos, 8)

	assert.Equal(t, 8, pos.Cursor)
	assert.Zero(t, grid.top, "the card's row shows")
	assert.Equal(t, []int{0}, pages)
	assert.Empty(t, grid.Point(win, &pos, 9), "a page in flight is not asked for again")
}
