// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// boardGrid is the shape of the grid on the 120x36 board: five cards across and two rows down.
var boardGrid = gridSize{cols: 5, rows: 2}

// fetchedMsg is what the fake fetch's command delivers, naming the pages it was asked for.
type fetchedMsg struct {
	// pages are the pages the grid asked for.
	pages []int
}

// fakeFetch records the pages the grid asks for.
type fakeFetch struct {
	// asked holds the pages of each call, in order.
	asked [][]int
}

// fetch records pages and returns a command that names them.
//
// Parameters:
//   - pages: the pages the grid asks for.
//
// Returns:
//   - tea.Cmd: a command that delivers a fetchedMsg.
func (f *fakeFetch) fetch(pages []int) tea.Cmd {
	f.asked = append(f.asked, pages)

	return func() tea.Msg { return fetchedMsg{pages: pages} }
}

// boardWindow returns the design albums with the first page loaded and the total known, as the
// boards list them.
func boardWindow() *paging.Window[sources.Album] {
	win := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	deliver(win, 0, listingPage(designAlbums(), 0, designAlbumCount))

	return win
}

// boardAlbumGrid returns a grid shaped like the board's, with a fake fetch.
func boardAlbumGrid() (*albumGrid, *fakeFetch) {
	fake := &fakeFetch{asked: nil}
	grid := newAlbumGrid(fake.fetch)
	grid.size = boardGrid

	return &grid, fake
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
		{"compact 80x24", layout.CompactMinWidth, panelHeight(layout.CompactMinHeight), gridSize{cols: 4, rows: 1}},
		{"full 120x36", layout.FullMinWidth - sidebarWidth, panelHeight(36), boardGrid},
		{"wide 200x50", 200 - sidebarWidth - upNextWidth, panelHeight(50), gridSize{cols: 7, rows: 3}},
		{"too small", 10, 5, gridSize{cols: 1, rows: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, gridSizeOf(tt.width, tt.height))

			grid := newAlbumGrid(nil)
			grid.fit(tt.width, tt.height)
			assert.Equal(t, tt.want.cols*tt.want.rows, grid.visible())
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
		{"right", "right", 2, designAlbumCount, 3, true},
		{"l wraps to the next row", "l", 4, designAlbumCount, 5, true},
		{"left wraps to the row before", "left", 5, designAlbumCount, 4, true},
		{"h stays on the first album", "h", 0, designAlbumCount, 0, true},
		{"right stays on the last album", "right", 22, 23, 22, true},
		{"down keeps the column", "down", 2, designAlbumCount, 7, true},
		{"k keeps the column", "k", 7, designAlbumCount, 2, true},
		{"up stays on the first row", "up", 2, designAlbumCount, 2, true},
		{"j stays on the last row", "j", 21, 23, 21, true},
		{"down to a short last row", "down", 19, 23, 22, true},
		{"page down", "pgdown", 2, designAlbumCount, 12, true},
		{"page down stops on the last row", "pgdown", 17, 23, 22, true},
		{"page up", "pgup", 12, designAlbumCount, 2, true},
		{"page up stops on the first row", "pgup", 7, designAlbumCount, 2, true},
		{"g", "g", 12, designAlbumCount, 0, true},
		{"home", "home", 12, designAlbumCount, 0, true},
		{"G", "G", 12, designAlbumCount, designAlbumCount - 1, true},
		{"end", "end", 12, designAlbumCount, designAlbumCount - 1, true},
		{"empty listing", "down", 0, 0, 0, true},
		{"other keys do not move", "x", 7, designAlbumCount, 7, false},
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
// cards show fetched, and v again going back to the list with nothing fetched.
func TestAlbumGridToggle(t *testing.T) {
	t.Parallel()

	grid, fake := boardAlbumGrid()
	win := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	pos := paging.Position{Cursor: 0, Offset: 0}

	cmd, ok := grid.key(viewToggleKey, win, &pos)
	require.True(t, ok)
	assert.True(t, grid.on)
	require.NotNil(t, cmd)
	assert.Equal(t, fetchedMsg{pages: []int{0}}, cmd())

	cmd, ok = grid.key(viewToggleKey, win, &pos)
	require.True(t, ok)
	assert.False(t, grid.on)
	assert.Nil(t, cmd)
	assert.Len(t, fake.asked, 1, "going back to the list fetches nothing")

	pos.Cursor = 12
	grid.top = 0

	_, ok = grid.key(viewToggleKey, boardWindow(), &pos)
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

			grid, fake := boardAlbumGrid()
			grid.on = tt.on
			pos := paging.Position{Cursor: 2, Offset: 0}

			cmd, ok := grid.key(tt.key, boardWindow(), &pos)

			assert.Equal(t, tt.handled, ok)
			assert.Nil(t, cmd, "the loaded first page needs no fetch")
			assert.Empty(t, fake.asked)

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

	grid, _ := boardAlbumGrid()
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
		_, ok := grid.key(step.key, win, &pos)
		require.True(t, ok)
		assert.Equal(t, step.cursor, pos.Cursor, "cursor after %s", step.key)
		assert.Equal(t, step.top, grid.top, "first row after %s", step.key)
	}

	pos.Cursor, grid.top = 0, 40

	_, ok := grid.key(keymap.Down, win, &pos)
	require.True(t, ok)
	assert.Equal(t, 0, grid.top, "a first row the cursor left behind starts where the grid drew it")
}

// TestAlbumGridPrefetch covers a move fetching the pages around the cursor that are neither
// loaded nor in flight, including every page a card in view comes from, and the next move
// asking only for the pages not asked for yet.
func TestAlbumGridPrefetch(t *testing.T) {
	t.Parallel()

	// pageSize is small enough that the cards in view come from two pages.
	const pageSize = 5

	grid, fake := boardAlbumGrid()
	grid.on = true
	win := paging.NewWindow[sources.Album](pageSize)
	deliver(win, 0, listingPage(designAlbums()[:pageSize], 0, designAlbumCount))

	pos := paging.Position{Cursor: 0, Offset: 0}

	cmd, ok := grid.key("G", win, &pos)
	require.True(t, ok)
	require.NotNil(t, cmd)
	require.Len(t, fake.asked, 1)

	first := grid.top * boardGrid.cols
	for card := first; card < min(first+grid.visible(), designAlbumCount); card++ {
		assert.Contains(t, fake.asked[0], card/pageSize, "the page of card %d is fetched", card)
	}

	assert.Equal(t, fetchedMsg{pages: fake.asked[0]}, cmd())

	_, ok = grid.key("k", win, &pos)
	require.True(t, ok)
	require.Len(t, fake.asked, 2)
	assert.Equal(t, []int{196}, fake.asked[1], "pages in flight are not asked for again")
}

// TestAlbumGridInModel covers the grid in the model: each window size fits it to the main
// panel, v shows it, the arrows move between its cards rather than seek, enter opens the album
// under the cursor as the list does, the album detail keeps v from the grid, a tab key closes
// the detail back to the grid, shift and an arrow still seek, and v goes back to the list.
func TestAlbumGridInModel(t *testing.T) {
	t.Parallel()

	m, ctrl, _ := newCompactModel(t)

	// sizes lists each window size with the cards that fit its main panel.
	sizes := []struct {
		width, height int
		size          gridSize
	}{
		{width: layout.FullMinWidth, height: 36, size: boardGrid},
		{width: 200, height: 50, size: gridSize{cols: 7, rows: 3}},
		{width: layout.CompactMinWidth, height: layout.CompactMinHeight, size: gridSize{cols: 4, rows: 1}},
	}

	for _, tt := range sizes {
		_, cmd := m.Update(tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		drain(t, m, cmd)

		assert.Equal(t, tt.size, m.view.shelf.grid.size, "%dx%d", tt.width, tt.height)
	}

	pressAndLoad(t, m, keyRune('v'))
	require.True(t, m.view.shelf.grid.on)
	assert.Contains(t, plainFrame(m), gridIcon+" Grid")

	// The mock expects no seek, so an arrow that seeks fails the test.
	pressAndLoad(t, m, keyCode(tea.KeyRight))
	assert.Equal(t, 1, m.view.shelf.albumList.Cursor)

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.NotNil(t, m.view.shelf.detail)
	assert.Equal(t, "Dummy", m.view.shelf.detail.album.Title)

	pressAndLoad(t, m, keyRune('v'))
	assert.True(t, m.view.shelf.grid.on, "the album detail keeps v from the grid")

	pressAndLoad(t, m, keyRune('2'))
	assert.Nil(t, m.view.shelf.detail)
	assert.True(t, m.view.shelf.grid.on, "the Albums tab goes back to the grid")

	ctrl.EXPECT().Seek(mock.Anything, mock.Anything).Return(nil).Once()

	pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift})

	pressAndLoad(t, m, keyRune('v'))
	assert.False(t, m.view.shelf.grid.on)
	assert.Equal(t, 1, m.view.shelf.albumList.Cursor, "the list keeps the grid's album")
}
