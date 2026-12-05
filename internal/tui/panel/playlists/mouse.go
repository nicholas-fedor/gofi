// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// rowZone is a row of the Playlists list. A click selects it and a double-click opens it. The
// wheel moves the cursor.
type rowZone struct {
	// Index is the playlist's place in the listing.
	Index int
}

// cardZone is a card of the Playlists grid. A click selects it and a double-click opens it. The
// wheel moves the cursor a card row.
type cardZone struct {
	// Index is the playlist's place in the listing.
	Index int
}

// toggleZone is a button of the List and Grid toggle in the Playlists panel's top border.
type toggleZone struct {
	// Grid reports whether the button shows the grid rather than the list.
	Grid bool
}

// columnZone is the title of a column of the playlists table that names an order the listed
// source offers. A click lists in that order, or runs it the other way when it is in use.
type columnZone struct {
	// Order is the order the column names.
	Order catalog.PlaylistSort
}

// Click acts on a click of one of the view's zones.
//
// A click on the source or the sort picker opens its menu, which takes every click while it shows.
// A row or a card selects its playlist. A button shows the list or the grid, as the view toggle key
// does when the other one shows. A column's title lists in its order, or runs the order in use the
// other way. While the detail shows, a click on its zones acts on it. A row
// selects its track. Play and Shuffle play the playlist from its first track that can play, and
// Shuffle turns shuffle on first. Add to queue adds the playlist, as A does. The back hint closes
// the detail, as esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Click(tag); ok {
		return cmd, true
	}

	if s.detail != nil {
		if s.detail.Backs(tag) {
			s.close()

			return nil, true
		}

		return s.detail.Click(tag)
	}

	switch zone := tag.(type) {
	case rowZone:
		return s.pointRow(zone.Index), true
	case columnZone:
		return s.sortBy(zone.Order), true
	case cardZone:
		s.grid.Point(s.playlists, zone.Index)

		return s.load(), true
	case toggleZone:
		if s.grid.On() == zone.Grid {
			return nil, true
		}

		cmd, _ := s.gridKey(keymap.ViewToggle)

		return cmd, true
	default:
		return nil, false
	}
}

// Context acts on a right click of a row or a card: it selects the playlist, as a click does, and
// gives its title and the entries of its context menu: Open, Play, Shuffle and Add to queue, and
// on one of gofi's own playlists Rename… and Delete…. The row that creates a playlist has no menu.
// While the detail shows, a right click of its row gives the detail's menu of the row.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the row's title and the view's own entries of its menu.
//   - tea.Cmd: what selecting the playlist started, or nil.
//   - bool: whether the zone has a menu.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if s.detail != nil {
		own, ok := s.detail.Context(tag)

		return own, nil, ok
	}

	if _, ok := tag.(view.BackgroundZone); ok {
		return s.background(), nil, true
	}

	switch tag.(type) {
	case rowZone, cardZone:
		// A playlist's row or card has a menu.
	default:
		return view.ContextMenu{}, nil, false
	}

	cmd, _ := s.Click(tag)

	playlist, ok := s.playlists.Focused()
	if !ok || s.creating() {
		return view.ContextMenu{}, cmd, false
	}

	own := view.ContextMenu{
		Title: playlist.Title, Entries: view.CollectionEntries(playMsg{shuffle: false}, playMsg{shuffle: true}),
		Places: nil,
	}

	if _, mine := s.ownRow(); mine && s.editsList() {
		own.Entries = append(own.Entries,
			menu.ContextItem{Ask: nil, Label: caption.RenameLabel, Key: keymap.Edit},
			menu.ContextItem{Ask: nil, Label: caption.DeleteLabel, Key: keymap.Remove},
		)
	}

	return own, cmd, true
}

// CursorZone returns the tag of the zone under the cursor, whose menu the menu key opens: the
// playlist's row or card, or the row under the detail's cursor while it shows.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if s.detail != nil {
		return s.detail.CursorZone()
	}

	if _, ok := s.playlists.Focused(); !ok {
		return nil
	}

	if s.grid.On() {
		return cardZone{Index: s.playlists.Cursor()}
	}

	return rowZone{Index: s.playlists.Cursor()}
}

// DoubleClick acts on a double-click of a row or a card, or of a track of the detail. On a row or
// a card, it selects the playlist and opens its detail, as enter does. On a track, it selects the
// track and plays from it.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if s.detail != nil {
		return s.detail.DoubleClick(tag)
	}

	switch zone := tag.(type) {
	case rowZone:
		return tea.Batch(s.pointRow(zone.Index), s.openDetail()), true
	case cardZone:
		s.grid.Point(s.playlists, zone.Index)

		return tea.Batch(s.load(), s.openDetail()), true
	default:
		return nil, false
	}
}

// Pick acts on a click with ctrl or shift held on a row of the playlist detail, which picks rows
// as the detail says. The list of playlists picks none.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//   - pick: how the click picks.
//
// Returns:
//   - tea.Cmd: nil, as picking a row loads nothing.
//   - bool: whether the zone is a row of the detail that shows.
func (s *State) Pick(tag any, pick view.Pick) (tea.Cmd, bool) {
	if s.detail == nil || s.Menu() {
		return nil, false
	}

	return nil, s.detail.Pick(tag, pick)
}

// Scroll acts on a step of the wheel over a row, a card or a track of the detail. Over a row or a
// track, it moves the cursor as the arrow keys do. Over a card, it moves the cursor a card row.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the playlists the view may now show, or nil.
//   - bool: whether the zone is one the view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Scroll(tag, key); ok {
		return cmd, true
	}

	if s.detail != nil {
		return nil, s.detail.Scroll(tag, key)
	}

	switch tag.(type) {
	case rowZone:
		return s.listingKey(key)
	case cardZone:
		cmd, _ := s.gridKey(key)

		return cmd, true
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
//   - tea.Cmd: the commands for the playlists the grid may now show, or nil.
//   - bool: whether the zone is a card of the grid.
func (s *State) ScrollSideways(tag any, key string) (tea.Cmd, bool) {
	if _, card := tag.(cardZone); !card || s.pickers.Menu() {
		return nil, false
	}

	cmd, _ := s.gridKey(key)

	return cmd, true
}

// play loads the tracks of the playlist under the cursor that can play and plays them from the
// first, in place of the queue, outside the update loop, as the detail's Play and Shuffle buttons
// do.
//
// Parameters:
//   - msg: the ask, which says whether shuffle turns on first.
//
// Returns:
//   - tea.Cmd: the command, or nil when the view lists no source or the cursor is on no loaded
//     playlist.
func (s *State) play(msg *playMsg) tea.Cmd {
	return s.withPlaylist(detail.Start(detail.PlayZone{Shuffle: msg.shuffle}, s.rt.Player))
}

// pointRow puts the cursor on a playlist a click picked and asks for the pages the list may now
// show.
//
// Parameters:
//   - index: the playlist's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) pointRow(index int) tea.Cmd {
	s.playlists.Point(index)

	return s.load()
}

// background returns the Playlists view's own menu, for a right click where no row or card lies:
// Show as grid or Show as list, Sort…, then Source…, Find… and Refresh. gofi's own lists take New
// playlist… in place of Find…, which finds only in a source's playlists.
//
// Returns:
//   - view.ContextMenu: the menu.
func (s *State) background() view.ContextMenu {
	layout := caption.ShowGridLabel
	if s.grid.On() {
		layout = caption.ShowListLabel
	}

	entries := []menu.ContextItem{view.LayoutEntry(layout), view.SortEntry()}

	if s.key != source.PlaylistsKey {
		return view.ContextMenu{Title: title, Entries: append(entries, view.BrowseEntries()...), Places: nil}
	}

	if s.editsList() {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.NewPlaylistLabel, Key: keymap.New})
	}

	entries = append(entries,
		menu.ContextItem{Ask: nil, Label: caption.SourceMenuLabel, Key: keymap.SourceMenu},
		menu.ContextItem{Ask: nil, Label: caption.RefreshLabel, Key: keymap.Refresh},
	)

	return view.ContextMenu{Title: title, Entries: entries, Places: nil}
}

// arrowed returns the playlists table's columns with an arrow on the title of the column the
// listing is ordered by: the playlist's name, A to Z, or its count, the most first.
//
// Parameters:
//   - columns: the table's columns, in the order of a row's cells.
//
// Returns:
//   - []table.Column: the columns, in a new slice.
func (s *State) arrowed(columns []table.Column) []table.Column {
	inUse, at := s.order.InUse(), -1

	for i := range columns {
		if named, ok := columnOrder(i); ok && named == inUse {
			at = i
		}
	}

	// The count lists the most first, and the name the lowest value first.
	return table.Arrowed(columns, at, (inUse == catalog.PlaylistTracks) != s.order.Reversed())
}

// markColumns marks the titles of the playlists table's columns that name an order the listed
// source offers, so a click lists in it.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the row of the table's header.
//   - columns: the table's columns, in the order of a row's cells.
//   - listed: the order of the listing, with the orders the source offers.
func markColumns(cv *canvas.Canvas, row int, columns []table.Column, listed *menu.Order[catalog.PlaylistSort]) {
	for i, col := range columns {
		named, ok := columnOrder(i)
		if !ok || !listed.Offers(named) {
			continue
		}

		cv.Mark(col.Col, row, col.Width, 1, columnZone{Order: named})
	}
}

// columnOrder returns the order a playlists table column lists in.
//
// Parameters:
//   - column: the column's place in a row's cells.
//
// Returns:
//   - catalog.PlaylistSort: the order.
//   - bool: whether the column names an order.
func columnOrder(column int) (catalog.PlaylistSort, bool) {
	switch column {
	case cellName:
		return catalog.PlaylistName, true
	case cellCount:
		return catalog.PlaylistTracks, true
	default:
		return 0, false
	}
}
