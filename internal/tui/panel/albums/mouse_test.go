// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	widget "github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestClick covers clicks on the view's zones:
//   - a click on a row or a card selects its album.
//   - a click on a button shows the list or the grid, and changes nothing on the one that shows.
//   - a click on a column's title lists the albums in its order.
//   - a zone of no view's is left alone.
func TestClick(t *testing.T) {
	t.Parallel()

	s, lineup := boardState(t)

	cmd, ok := s.Click(rowZone{Index: 5})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, 5, s.albums.Cursor())

	cmd, ok = s.Click(toggleZone{Grid: false})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, s.grid.On(), "the list shows already")

	_, ok = s.Click(toggleZone{Grid: true})
	require.True(t, ok)
	assert.True(t, s.grid.On())

	cmd, ok = s.Click(cardZone{Index: 8})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, 8, s.albums.Cursor())

	cmd, ok = s.Click(columnZone{Order: catalog.SortName})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, catalog.SortName, s.order.inUse(s.artist))
	assert.Equal(t, uint64(1), lineup.gen, "a new order stays in its generation")

	cmd, ok = s.Click("other")
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestContext covers a right click on a row or a card selecting its album and giving its title and
// the entries of its context menu, and a right click elsewhere giving none.
func TestContext(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	own, cmd, ok := s.Context(rowZone{Index: 5})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, 5, s.albums.Cursor())
	assert.Equal(t, view.ContextMenu{Title: "Kid A", Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.OpenLabel, Key: keymap.Enter},
		{Ask: playMsg{shuffle: false}, Label: caption.PlayLabel, Key: ""},
		{Ask: playMsg{shuffle: true}, Label: caption.ShuffleLabel, Key: ""},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
	}}, own)

	_, cmd, ok = s.Context(cardZone{Index: 8})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, 8, s.albums.Cursor())

	own, cmd, ok = s.Context(toggleZone{Grid: true})
	assert.False(t, ok)
	assert.Zero(t, own)
	assert.Nil(t, cmd)
}

// TestClickDetailRowWhileClosed covers a click on a row of the album detail while the detail is
// closed.
//
// The view leaves it alone and its cursor stays.
func TestClickDetailRowWhileClosed(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	require.False(t, s.detail.Showing())

	cmd, ok := s.Click(widget.RowZone{Index: 1})
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, library.AlbumsCursor, s.albums.Cursor())
}

// TestDoubleClick covers a double-click on a row or a card selecting its album and asking to open
// its album detail, and a zone that opens nothing.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	for _, zone := range []any{rowZone{Index: 1}, cardZone{Index: 1}} {
		s, _ := boardState(t)

		cmd, ok := s.DoubleClick(zone)
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.Equal(t, 1, s.albums.Cursor())

		settle(t, s, cmd)

		album, open := s.detail.Album()
		require.True(t, open, "the album detail shows")
		assert.Equal(t, library.BoardAlbums()[1], album)
	}

	s, _ := boardState(t)

	_, ok := s.DoubleClick(toggleZone{Grid: true})
	assert.False(t, ok)
}

// TestScroll covers the wheel over a row, which scrolls the list 3 rows, and over a card, which
// scrolls the grid a card row, both leaving the cursor on its album. Elsewhere it does nothing.
func TestScroll(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	offset := s.albums.Visible(25).Offset

	cmd, ok := s.Scroll(rowZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, library.AlbumsCursor, s.albums.Cursor())
	assert.Equal(t, offset+3, s.albums.Visible(25).Offset)

	showGrid(s, fullWidth, fullHeight)

	before, _ := s.grid.Span(fullWidth, fullHeight, s.albums.Cursor(), s.albums.Bound())

	cmd, ok = s.Scroll(cardZone{Index: 0}, keymap.Down)
	require.True(t, ok)
	settle(t, s, cmd)
	cols, _ := gridShape(t, s, fullWidth, fullHeight)
	after, _ := s.grid.Span(fullWidth, fullHeight, s.albums.Cursor(), s.albums.Bound())
	assert.Equal(t, library.AlbumsCursor, s.albums.Cursor())
	assert.Equal(t, before+cols, after, "the grid scrolls a card row")

	_, ok = s.Scroll(columnZone{Order: catalog.SortName}, keymap.Down)
	assert.False(t, ok)
}

// TestScrollTo covers a press or a drag on the list's scrollbar, which shows the window it chose
// with the cursor left on its album. The window of another bar is not the view's. While the album
// detail shows, its scrollbar's window goes to it.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	cursor := s.albums.Cursor()

	cmd, ok := s.ScrollTo(scrollbar.To{ID: listBar{}, First: 400, Visible: 25})
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, 400, s.albums.Visible(25).Offset)
	assert.Equal(t, cursor, s.albums.Cursor())

	_, ok = s.ScrollTo(scrollbar.To{ID: "other", First: 0, Visible: 25})
	assert.False(t, ok)
}

// TestScrollToGrid covers a press or a drag on the grid's scrollbar, which the drawn grid marks.
// The grid shows the card rows from the one nearest the first row of the bar's window, and the
// cursor stays on its album.
func TestScrollToGrid(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	cursor := s.albums.Cursor()

	showGrid(s, fullWidth, fullHeight)

	var bar scrollbar.Zone

	for _, zone := range listCanvas(t, s, fullWidth, fullHeight).Zones() {
		if found, ok := zone.Tag.(scrollbar.Zone); ok {
			bar = found
		}
	}

	require.NotNil(t, bar.ID, "the albums run past the grid")

	cmd, ok := s.ScrollTo(scrollbar.To{ID: bar.ID, First: 3 * bar.Visible, Visible: bar.Visible})
	require.True(t, ok)
	settle(t, s, cmd)

	first, cards := s.grid.Span(fullWidth, fullHeight, s.albums.Cursor(), s.albums.Bound())
	assert.Equal(t, 3*cards, first, "the card rows three windows down show")
	assert.Equal(t, cursor, s.albums.Cursor())
}

// TestScrollSideways covers a sideways step of the wheel over a card, which moves the cursor a
// card. Over a row of the list it does nothing.
func TestScrollSideways(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	_, ok := s.ScrollSideways(rowZone{Index: 0}, keymap.Right)
	assert.False(t, ok, "the list has no sideways")

	showGrid(s, fullWidth, fullHeight)

	cmd, ok := s.ScrollSideways(cardZone{Index: 0}, keymap.Right)
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, library.AlbumsCursor+1, s.albums.Cursor())

	cmd, _ = s.ScrollSideways(cardZone{Index: 0}, keymap.Left)
	settle(t, s, cmd)
	assert.Equal(t, library.AlbumsCursor, s.albums.Cursor())
}

// TestColumnOrder covers the columns that name an order and the ones that name none.
func TestColumnOrder(t *testing.T) {
	t.Parallel()

	for cell, want := range map[int]catalog.AlbumSort{
		grid.CellTitle: catalog.SortName, grid.CellArtist: catalog.SortArtist, grid.CellYear: catalog.SortYear,
		cellLength: catalog.SortLength, cellTracks: catalog.SortTracks, cellGenre: catalog.SortGenre,
		cellAdded: catalog.SortAdded,
	} {
		order, ok := columnOrder(cell)

		assert.True(t, ok)
		assert.Equal(t, want, order)
	}

	_, ok := columnOrder(cellAdded + 1)
	assert.False(t, ok, "past the last column")
}

// TestArrowed covers the arrow on the title of the column the listing is ordered by. It is down on
// Added while the newest come first, up on Year while the oldest do, and each the other way when
// the order runs the other way.
//
// A title aligned right takes the arrow before it. An order that is not a column's leaves every
// title without an arrow.
func TestArrowed(t *testing.T) {
	t.Parallel()

	columns := []table.Column{
		{Title: "Album", Col: 2, Width: 10, AlignRight: false},
		{Title: "Artist", Col: 14, Width: 10, AlignRight: false},
		{Title: "Year", Col: 26, Width: 4, AlignRight: false},
		{Title: "Length", Col: 32, Width: 6, AlignRight: true},
		{Title: "Trk", Col: 40, Width: 3, AlignRight: true},
		{Title: "Genre", Col: 45, Width: 8, AlignRight: false},
		{Title: "Added", Col: 55, Width: 8, AlignRight: true},
	}

	titles := func(cols []table.Column) []string {
		out := make([]string, 0, len(cols))
		for _, col := range cols {
			out = append(out, col.Title)
		}

		return out
	}

	assert.Equal(t, "↓Added", titles(arrowed(columns, catalog.SortAdded, false))[cellAdded])
	assert.Equal(t, "↑Added", titles(arrowed(columns, catalog.SortAdded, true))[cellAdded])
	assert.Equal(t, "Year↑", titles(arrowed(columns, catalog.SortYear, false))[grid.CellYear])
	assert.Equal(t, "Year↓", titles(arrowed(columns, catalog.SortYear, true))[grid.CellYear])
	assert.Equal(t, "Album↑", titles(arrowed(columns, catalog.SortName, false))[grid.CellTitle])
	assert.Equal(t, titles(columns), titles(arrowed(columns, catalog.SortPlays, false)), "no column names the order")
	assert.Equal(t, "Year", columns[grid.CellYear].Title, "the columns given stay as they are")
}

// TestBackground covers a right click on the panel's background giving the Albums view's own menu.
// Its entries are Show as grid while the list shows, Sort…, Source…, Find…, and Refresh.
func TestBackground(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	own, cmd, ok := s.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, view.ContextMenu{
		Title: title, Entries: append([]menu.ContextItem{
			view.LayoutEntry(caption.ShowGridLabel), view.SortEntry(),
		}, view.BrowseEntries()...), Places: nil,
	}, own)
}

// TestCursorZone covers the zone the menu key opens a menu at. That is the row under the cursor,
// the card in the grid, and the detail's track row while the detail shows.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	_, _, ok := s.Context(rowZone{Index: 5})
	require.True(t, ok)
	assert.Equal(t, rowZone{Index: 5}, s.CursorZone())

	s.grid.Key(keymap.ViewToggle, s.albums)
	assert.Equal(t, cardZone{Index: 5}, s.CursorZone(), "the grid")
}
