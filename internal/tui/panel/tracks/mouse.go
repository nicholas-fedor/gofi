// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listBar names the scrollbar of the Tracks view in its [scrollbar.Zone].
type listBar struct{}

// rowZone is a row of the Tracks view. A click selects the track, and a double-click plays it.
// The wheel scrolls the list.
type rowZone struct {
	// Index is the track's place in the listing.
	Index int
}

// columnZone is the title of a Tracks table column whose order the active source offers. A click
// lists in that order, or runs it the other way when it is in use.
type columnZone struct {
	// Order is the order the column names.
	Order catalog.TrackSort
}

// Click acts on a click. While a menu shows, it takes every click: one on an entry chooses it, as
// enter does with the cursor on it, and one outside the menu closes it. Otherwise a click on a row
// puts the cursor on the track and drops the tracks the user picked, one on a picker opens its
// menu, as ctrl+s and ctrl+o do, and one on a column's title lists in its order, or runs the order
// in use the other way.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or what an entry chosen starts,
//     or nil.
//   - bool: whether the click is the Tracks view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Click(tag); ok {
		return cmd, true
	}

	switch zone := tag.(type) {
	case rowZone:
		s.list.Selection.Clear()

		return s.point(zone.Index), true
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

// Context acts on a right click of a row. On a track the user picked it returns the menu of every
// track picked, titled with their count: Play, Play next and Add to queue. On any other track it
// drops the tracks picked, puts the cursor on the track, as a click does, and returns the entries
// of its context menu that are the view's own: Play, Play next, Add to queue and Add album.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the menu's title and the view's own entries.
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
//   - bool: whether the zone is a row.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if _, ok := tag.(view.BackgroundZone); ok {
		return s.background(), nil, true
	}

	zone, ok := tag.(rowZone)
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	if s.list.Selection.Has(zone.Index) {
		cmd := s.point(zone.Index)
		title := format.Tracks(s.list.Selection.Len())

		return view.ContextMenu{Title: title, Entries: view.PlayEntries(), Places: nil}, cmd, true
	}

	s.list.Selection.Clear()

	cmd := s.point(zone.Index)
	row, _ := s.Focused()

	return view.ContextMenu{Title: row.Title(), Entries: view.TrackEntries(), Places: nil}, cmd, true
}

// CursorZone returns the tag of the row of the track under the cursor, whose menu the menu key
// opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if _, ok := s.Focused(); !ok {
		return nil
	}

	return rowZone{Index: s.list.Cursor()}
}

// DoubleClick acts on a double-click of a row: it plays the track, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show and the play command, or nil.
//   - bool: whether the zone is one the Tracks view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(rowZone)
	if !ok {
		return nil, false
	}

	load := s.point(zone.Index)
	play, _ := s.Key(keymap.Enter, "")

	return tea.Batch(load, play), true
}

// Pick acts on a click with ctrl or shift held on a row: ctrl picks the track, or drops it while
// it is picked, and shift picks the tracks from the anchor to it. The cursor moves to the track.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//   - pick: how the click picks.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
//   - bool: whether the zone is a row, which a menu that shows leaves to a plain click.
func (s *State) Pick(tag any, pick view.Pick) (tea.Cmd, bool) {
	zone, ok := tag.(rowZone)
	if !ok || s.Menu() {
		return nil, false
	}

	switch pick {
	case view.PickRange:
		s.list.ExtendTo(zone.Index)
	case view.PickOne:
		s.list.SelectAt(zone.Index)
	default:
		return nil, false
	}

	return s.load(), true
}

// Scroll acts on a step of the wheel. Over a row it scrolls the list 3 rows and leaves the cursor
// on its track. Over the open menu it moves the menu's cursor, as the arrow keys do. While a menu
// shows, the wheel elsewhere does nothing.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for no zone.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
//   - bool: whether the step is the Tracks view's.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Scroll(tag, key); ok {
		return cmd, true
	}

	if _, ok := tag.(rowZone); !ok {
		return nil, false
	}

	s.list.Wheel(key)

	return s.load(), true
}

// ScrollTo shows the window of tracks that a press or a drag on the view's scrollbar chose. The
// cursor stays on its track, which may then lie outside the window.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the view may now show, or nil while a drag moves the thumb.
//   - bool: whether the window is of the view's scrollbar.
func (s *State) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	if _, ok := to.ID.(listBar); !ok {
		return nil, false
	}

	s.list.ScrollTo(to.First, to.Visible)

	return s.list.LoadFor(to, s.load), true
}

// point puts the cursor on a track a click picked and leaves the rows that show where they are.
// It requests the tracks the list may now show.
//
// Parameters:
//   - index: the track's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
func (s *State) point(index int) tea.Cmd {
	s.list.Point(index)

	return s.load()
}

// background returns the Tracks view's own menu, for a right click where no row lies: Sort…,
// Source…, Find… and Refresh.
//
// Returns:
//   - view.ContextMenu: the menu.
func (s *State) background() view.ContextMenu {
	entries := append([]menu.ContextItem{view.SortEntry()}, view.BrowseEntries()...)

	return view.ContextMenu{Title: title, Entries: entries, Places: nil}
}

// markColumns marks the title of each Tracks table column whose order the active source offers.
// A click on a marked title lists in that order.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the row of the table's header.
//   - columns: the table's columns, in the order of a row's cells.
//   - listed: the order of the listing, with the orders the active source offers.
func markColumns(cv *canvas.Canvas, row int, columns []table.Column, listed *menu.Order[catalog.TrackSort]) {
	for i, col := range columns {
		named, ok := columnOrder(i)
		if !ok || !listed.Offers(named) {
			continue
		}

		cv.MarkHover(col.Col, row, col.Width, 1, columnZone{Order: named})
	}
}

// arrowed returns the Tracks table's columns with an arrow on the title of the column the listing
// is ordered by: up while its lowest value comes first, down while its highest does. The arrow
// follows a title aligned left and comes before one aligned right.
//
// Parameters:
//   - columns: the table's columns, in the order of a row's cells.
//   - listed: the order the listing runs in.
//
// Returns:
//   - []table.Column: the columns, in a new slice.
func arrowed(columns []table.Column, listed *menu.Order[catalog.TrackSort]) []table.Column {
	at := -1

	for i := range columns {
		if named, ok := columnOrder(i); ok && named == listed.InUse() {
			at = i
		}
	}

	// Every order with a column lists the lowest value first.
	return table.Arrowed(columns, at, listed.Reversed())
}

// columnOrder returns the order a Tracks table column lists in.
//
// Parameters:
//   - column: the column's place in a row's cells.
//
// Returns:
//   - catalog.TrackSort: the order.
//   - bool: whether the column has an order.
func columnOrder(column int) (catalog.TrackSort, bool) {
	switch column {
	case cellTitle:
		return catalog.TrackTitle, true
	case cellArtist:
		return catalog.TrackArtist, true
	case cellAlbum:
		return catalog.TrackAlbum, true
	case cellLength:
		return catalog.TrackLength, true
	default:
		return 0, false
	}
}
