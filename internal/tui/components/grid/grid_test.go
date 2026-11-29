// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// boardGrid is the shape of the grid on the 120x36 board: five cards across and two rows down.
var boardGrid = gridSize{cols: 5, rows: 2}

// newBoardGrid returns a grid shaped like the board's.
func newBoardGrid() *State {
	g := New()
	g.size = boardGrid

	return &g
}

// TestGridSizeOf covers the cards that fit the main panel at each design size:
//   - one row of four in the compact layout's 80x24 panel.
//   - two rows of five in the full layout's 120x36 panel, as the board shows.
//   - three rows of seven beside the Up next panel at 200x50.
//
// A panel too small for a card still holds one.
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

			g := New()
			g.Fit(tt.width, tt.height)
			assert.Equal(t, tt.want.cols*tt.want.rows, g.Visible())
			assert.Equal(t, tt.want.cols, g.size.cols)
		})
	}
}

// TestGridMoved covers each movement key on the board's grid of five by two:
//   - across in reading order, with a wrap between rows.
//   - down and up within the column.
//   - by a page of rows.
//   - to either end.
//   - staying put on the edges.
//
// A short last row takes the cursor to the last album.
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
		{"right", "right", 2, library.AlbumsCount, 3, true},
		{"l wraps to the next row", "l", 4, library.AlbumsCount, 5, true},
		{"left wraps to the row before", "left", 5, library.AlbumsCount, 4, true},
		{"h stays on the first album", "h", 0, library.AlbumsCount, 0, true},
		{"right stays on the last album", "right", 22, 23, 22, true},
		{"down keeps the column", "down", 2, library.AlbumsCount, 7, true},
		{"k keeps the column", "k", 7, library.AlbumsCount, 2, true},
		{"up stays on the first row", "up", 2, library.AlbumsCount, 2, true},
		{"j stays on the last row", "j", 21, 23, 21, true},
		{"down to a short last row", "down", 19, 23, 22, true},
		{"page down", "pgdown", 2, library.AlbumsCount, 12, true},
		{"page down stops on the last row", "pgdown", 17, 23, 22, true},
		{"page up", "pgup", 12, library.AlbumsCount, 2, true},
		{"page up stops on the first row", "pgup", 7, library.AlbumsCount, 2, true},
		{"g", "g", 12, library.AlbumsCount, 0, true},
		{"home", "home", 12, library.AlbumsCount, 0, true},
		{"G", "G", 12, library.AlbumsCount, library.AlbumsCount - 1, true},
		{"end", "end", 12, library.AlbumsCount, library.AlbumsCount - 1, true},
		{"empty listing", "down", 0, 0, 0, true},
		{"other keys do not move", "x", 7, library.AlbumsCount, 7, false},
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

	g := newBoardGrid()
	l := listOf(pagerOf(library.BoardAlbums(), library.AlbumsCount))

	require.True(t, g.Key(keymap.ViewToggle, l))
	assert.True(t, g.On())
	assert.Equal(t, []int{0}, asked(l.LoadAround(t.Context(), testGen, g.Visible())))

	require.True(t, g.Key(keymap.ViewToggle, l))
	assert.False(t, g.On())
	assert.Empty(t, asked(l.Load(t.Context(), testGen)), "going back to the list asks for nothing more")

	board := boardList(t)
	board.Point(12)
	g.top = 0

	require.True(t, g.Key(keymap.ViewToggle, board))
	assert.Equal(t, 12, board.Cursor(), "the grid opens on the list's album")
	assert.Equal(t, 1, g.top, "the grid opens scrolled to the cursor's row")
}

// TestAlbumGridKeysLeftToTheList covers the grid leaving every key but v to the list while it
// is off. While it shows, it leaves enter, a and the list's other keys to the list. So they act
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

			g := newBoardGrid()
			g.on = tt.on
			board := boardList(t)
			board.Point(2)

			assert.Equal(t, tt.handled, g.Key(tt.key, board))
			assert.Empty(t, asked(board.LoadAround(t.Context(), testGen, g.Visible())),
				"the loaded first page needs no fetch")

			if !tt.handled {
				assert.Equal(t, 2, board.Cursor(), "a key left to the list does not move the cursor")
			}
		})
	}
}

// TestAlbumGridScrolls covers the cursor moving the grid's first row only as far as keeps the
// cursor's row in view, from the rows the grid last drew.
func TestAlbumGridScrolls(t *testing.T) {
	t.Parallel()

	g := newBoardGrid()
	g.on = true
	board := boardList(t)
	board.Point(7)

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
		require.True(t, g.Key(step.key, board))
		assert.Equal(t, step.cursor, board.Cursor(), "cursor after %s", step.key)
		assert.Equal(t, step.top, g.top, "first row after %s", step.key)
	}

	board.Point(0)
	g.top = 40

	require.True(t, g.Key(keymap.Down, board))
	assert.Equal(t, 0, g.top, "a first row the cursor left behind starts where the grid drew it")
}

// TestAlbumGridPrefetch covers a move asking for the pages around the cursor that are neither
// loaded nor in flight. Those include every page a card in view comes from. The next move asks
// only for the pages not asked for yet.
func TestAlbumGridPrefetch(t *testing.T) {
	t.Parallel()

	g := newBoardGrid()
	g.on = true
	board := boardList(t)

	require.True(t, g.Key("G", board))

	pages := asked(board.LoadAround(t.Context(), testGen, g.Visible()))
	require.NotEmpty(t, pages)

	first := g.top * boardGrid.cols
	for card := first; card < min(first+g.Visible(), library.AlbumsCount); card++ {
		assert.Contains(t, pages, card/catalog.DefaultPageSize, "the page of card %d is asked for", card)
	}

	require.True(t, g.Key("k", board))
	assert.Empty(t, asked(board.LoadAround(t.Context(), testGen, g.Visible())),
		"pages in flight are not asked for again")
}

// TestGridSpan covers the cards a panel shows. They start from the first card of the card row the
// grid scrolled to, while it keeps the cursor's row in view. Once the grid left the cursor's row
// behind, they start from the cursor's row.
func TestGridSpan(t *testing.T) {
	t.Parallel()

	g := newBoardGrid()

	first, cards := g.Span(fullWidth, fullHeight, 2, library.AlbumsCount)
	assert.Equal(t, 0, first)
	assert.Equal(t, 10, cards)

	g.top = 3

	first, _ = g.Span(fullWidth, fullHeight, 2, library.AlbumsCount)
	assert.Equal(t, 0, first, "the cursor's row shows")

	first, _ = g.Span(fullWidth, fullHeight, 17, library.AlbumsCount)
	assert.Equal(t, 15, first, "the grid keeps its first row while the cursor's row shows")

	g.Rewind()
	assert.Zero(t, g.top)
}

// TestGridPoint covers a click on a card moving the cursor to it, keeping the rows in view where
// they are.
func TestGridPoint(t *testing.T) {
	t.Parallel()

	g := newBoardGrid()
	board := boardList(t)

	g.Point(board, 8)

	assert.Equal(t, 8, board.Cursor())
	assert.Zero(t, g.top, "the card's row shows")
}

// TestSize covers the cards across and down as Fit last measured them.
func TestSize(t *testing.T) {
	t.Parallel()

	g := New()
	g.Fit(fullWidth, fullHeight)

	cols, rows := g.Size()
	assert.Equal(t, boardGrid.cols, cols)
	assert.Equal(t, boardGrid.rows, rows)
}

// TestShown covers the rows of the cards the grid shows in a panel, as it lays them out. It
// leaves out the cards whose rows are still loading, and shows none while every card loads.
func TestShown(t *testing.T) {
	t.Parallel()

	g := New()
	g.Fit(fullWidth, fullHeight)

	board := boardList(t)

	shown := g.shown(board, fullWidth, fullHeight)
	require.Len(t, shown, 10)
	assert.Equal(t, "Mezzanine", shown[0].Title)

	board.Point(100)

	assert.Len(t, g.shown(board, fullWidth, fullHeight), 5, "the cards of the second page have not loaded")

	cols, rows := g.Size()
	assert.Equal(t, 5, cols)
	assert.Equal(t, 2, rows)

	board.Window.Reset()
	assert.Empty(t, g.shown(board, fullWidth, fullHeight), "the cards still loading are left out")
	assert.Equal(t, []catalog.Album{}, g.shown(board, fullWidth, fullHeight))
}
