// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listBar names the scrollbar of the Albums list in its [scrollbar.Zone].
type listBar struct{}

// rowZone is a row of the Albums list. A click selects it and a double-click opens it. The wheel
// over it moves the cursor.
type rowZone struct {
	// Index is the album's place in the listing.
	Index int
}

// cardZone is a card of the Albums grid. A click selects it and a double-click opens it. The
// wheel over it scrolls the grid a card row.
type cardZone struct {
	// Index is the album's place in the listing.
	Index int
}

// toggleZone is a button of the List and Grid toggle in the Albums panel's top border.
type toggleZone struct {
	// Grid reports whether the button shows the grid rather than the list.
	Grid bool
}

// columnZone is the title of a column of the Albums table that has an order of its own, which a
// click lists the albums in.
type columnZone struct {
	// Order is the column's order.
	Order catalog.AlbumSort
}

// Click acts on a click of one of the Albums view's zones. A picker opens its menu, which takes
// every click while it shows, and the album detail takes the clicks while it shows. Otherwise:
//   - a row or a card selects its album.
//   - a button shows the list or the grid, as the view toggle key does when the other one shows.
//   - a column's title lists the albums in its order, as choosing it in the sort menu does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the commands for the albums the view may now show, or nil.
//   - bool: whether the zone is the Albums view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Click(tag); ok {
		s.settleShelf()

		return cmd, true
	}

	if s.detail.Showing() {
		return s.detail.Click(tag)
	}

	switch zone := tag.(type) {
	case rowZone:
		return s.pointRow(zone.Index), true
	case cardZone:
		s.grid.Point(s.albums, zone.Index)

		return s.load(), true
	case toggleZone:
		if s.grid.On() == zone.Grid {
			return nil, true
		}

		s.grid.Key(keymap.ViewToggle, s.albums)

		return s.load(), true
	case columnZone:
		return s.sortBy(zone.Order), true
	default:
		return nil, false
	}
}

// Hover puts the cursor of the open source or sort menu on the entry the pointer is over.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (s *State) Hover(tag any) {
	s.pickers.Hover(tag)
}

// Context acts on a right click of a row or a card: it selects the album, as a click does, and
// gives the entries of its context menu: Open, Play, Shuffle and Add to queue. While the album
// detail shows, it takes the right click, and a track's row gives the track's entries.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the row's title and the view's own entries of its menu.
//   - tea.Cmd: what moving the cursor started, or nil.
//   - bool: whether the zone has a menu.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if s.detail.Showing() {
		return s.detail.Context(tag)
	}

	if _, ok := tag.(view.BackgroundZone); ok {
		return s.background(), nil, true
	}

	switch tag.(type) {
	case rowZone, cardZone:
		cmd, _ := s.Click(tag)
		row, _ := s.Focused()

		entries := view.CollectionEntries(playMsg{shuffle: false}, playMsg{shuffle: true})

		return view.ContextMenu{Title: row.Title(), Entries: entries, Places: nil}, cmd, true
	default:
		return view.ContextMenu{}, nil, false
	}
}

// CursorZone returns the tag of the zone under the cursor, whose menu the menu key opens: the
// album's row or card, or the track's row while the detail shows.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if s.detail.Showing() {
		return s.detail.CursorZone()
	}

	if _, ok := s.albums.Focused(); !ok {
		return nil
	}

	if s.grid.On() {
		return cardZone{Index: s.albums.Cursor()}
	}

	return rowZone{Index: s.albums.Cursor()}
}

// DoubleClick acts on a double-click of a row or a card: it selects the album and opens its album
// detail, as enter does. In the album detail, a double-click on a track plays the album from it.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the commands of the selection and the open, or nil.
//   - bool: whether the zone is one the Albums view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if s.detail.Showing() {
		return s.detail.DoubleClick(tag)
	}

	switch tag.(type) {
	case rowZone, cardZone:
		picked, _ := s.Click(tag)

		return tea.Batch(picked, s.openFocused()), true
	default:
		return nil, false
	}
}

// Pick acts on a click with ctrl or shift held on a track's row of the album detail, which picks
// tracks as the detail says. The list of albums picks none.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//   - pick: how the click picks.
//
// Returns:
//   - tea.Cmd: nil, as picking a track loads nothing.
//   - bool: whether the zone is a track's row of the detail that shows.
func (s *State) Pick(tag any, pick view.Pick) (tea.Cmd, bool) {
	if !s.detail.Showing() || s.Menu() {
		return nil, false
	}

	return s.detail.Pick(tag, pick)
}

// Scroll acts on a step of the wheel over a row or a card. Over a row it scrolls the list 3 rows,
// and over a card the grid a card row, and both leave the cursor on its album. The grid scrolls the
// same way over the blank part of the panel around its cards. An open menu, and then the album
// detail, take the steps while they show.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the albums the view may now show, or nil.
//   - bool: whether the zone is one the Albums view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Scroll(tag, key); ok {
		return cmd, true
	}

	if s.detail.Showing() {
		return s.detail.Scroll(tag, key)
	}

	switch tag.(type) {
	case rowZone:
		s.albums.Wheel(key)

		return s.load(), true
	case cardZone:
		s.grid.Wheel(key, s.albums)

		return s.load(), true
	case view.BackgroundZone:
		if !s.grid.On() {
			return nil, false
		}

		s.grid.Wheel(key, s.albums)

		return s.load(), true
	default:
		return nil, false
	}
}

// ScrollSideways moves the cursor a card for a sideways step of the wheel over the grid, as the
// left and right keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Left or keymap.Right.
//
// Returns:
//   - tea.Cmd: the commands for the albums the grid may now show, or nil.
//   - bool: whether the zone is a card of the grid.
func (s *State) ScrollSideways(tag any, key string) (tea.Cmd, bool) {
	if _, card := tag.(cardZone); !card || s.detail.Showing() || s.pickers.Menu() {
		return nil, false
	}

	s.grid.Key(key, s.albums)

	return s.load(), true
}

// ScrollTo shows the window a press or a drag on a scrollbar chose: albums on the list's or
// the grid's, or tracks on the open detail's. The cursor stays on its row.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the commands for the albums the list may now show, or nil while a drag moves the thumb.
//   - bool: whether the window is of the view's scrollbar.
func (s *State) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	if s.detail.Showing() {
		return nil, s.detail.ScrollTo(to)
	}

	if s.grid.ScrollTo(to, s.albums) {
		return s.albums.LoadFor(to, s.load), true
	}

	if _, ok := to.ID.(listBar); !ok {
		return nil, false
	}

	s.albums.ScrollTo(to.First, to.Visible)

	return s.albums.LoadFor(to, s.load), true
}

// pointRow puts the cursor on a row that a click picked and asks for the albums the list may now
// show.
//
// Parameters:
//   - index: the row.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) pointRow(index int) tea.Cmd {
	s.albums.Point(index)

	return s.load()
}

// background returns the Albums view's own menu, for a right click where no row or card lies:
// Show as grid or Show as list, Sort…, Source…, Find… and Refresh.
//
// Returns:
//   - view.ContextMenu: the menu.
func (s *State) background() view.ContextMenu {
	layout := caption.ShowGridLabel
	if s.grid.On() {
		layout = caption.ShowListLabel
	}

	entries := append([]menu.ContextItem{view.LayoutEntry(layout), view.SortEntry()}, view.BrowseEntries()...)

	return view.ContextMenu{Title: title, Entries: entries, Places: nil}
}

// markColumns marks the titles of the Albums table's columns that name an order the active source
// offers: the album name, the artist, the year, the length, the track count, the genre and the
// time added.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the header row.
//   - columns: the table's columns, in the order of a row's cells.
//   - offered: the orders the active source lists in.
func markColumns(cv *canvas.Canvas, row int, columns []table.Column, offered []catalog.AlbumSort) {
	for i, col := range columns {
		named, ok := columnOrder(i)
		if !ok || !slices.Contains(offered, named) {
			continue
		}

		cv.MarkHover(col.Col, row, col.Width, 1, columnZone{Order: named})
	}
}

// arrowed returns the Albums table's columns with an arrow on the title of the column the listing
// is ordered by: up while its lowest value comes first, down while its highest does. The arrow
// follows a title aligned left and comes before one aligned right.
//
// Parameters:
//   - columns: the table's columns, in the order of a row's cells.
//   - inUse: the order in use.
//   - reversed: whether the order runs the other way.
//
// Returns:
//   - []table.Column: the columns, in a new slice.
func arrowed(columns []table.Column, inUse catalog.AlbumSort, reversed bool) []table.Column {
	at := -1

	for i := range columns {
		if named, ok := columnOrder(i); ok && named == inUse {
			at = i
		}
	}

	// Recently added, Tracks and Length list the highest value first, and the other orders the
	// lowest.
	highest := inUse == catalog.SortAdded || inUse == catalog.SortTracks || inUse == catalog.SortLength

	return table.Arrowed(columns, at, highest != reversed)
}

// columnOrder returns the order an Albums table column lists in.
//
// Parameters:
//   - cell: the column's place in a row's cells.
//
// Returns:
//   - catalog.AlbumSort: the order.
//   - bool: false for a column without an order.
func columnOrder(cell int) (catalog.AlbumSort, bool) {
	switch cell {
	case grid.CellTitle:
		return catalog.SortName, true
	case grid.CellArtist:
		return catalog.SortArtist, true
	case grid.CellYear:
		return catalog.SortYear, true
	case cellLength:
		return catalog.SortLength, true
	case cellTracks:
		return catalog.SortTracks, true
	case cellGenre:
		return catalog.SortGenre, true
	case cellAdded:
		return catalog.SortAdded, true
	default:
		return catalog.SortAdded, false
	}
}
