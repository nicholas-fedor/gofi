// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listBar names the scrollbar of the Playlists list in its [scrollbar.Zone].
type listBar struct{}

// rowZone is a row of the Playlists list. A click selects it and a double-click opens it. The
// wheel moves the cursor.
type rowZone struct {
	// Index is the playlist's place in the listing.
	Index int
}

// cardZone is a card of the Playlists grid. A click selects it and a double-click opens it. The
// wheel scrolls the grid a card row.
type cardZone struct {
	// Index is the playlist's place in the listing.
	Index int
}

// toggleZone is a button of the List and Grid toggle in the Playlists panel's top border.
type toggleZone struct {
	// Grid reports whether the button shows the grid rather than the list.
	Grid bool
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

// Hover puts the cursor of the open source or sort menu on the entry the pointer is over.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (s *State) Hover(tag any) {
	s.pickers.Hover(tag)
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

	if _, editable := s.editableRow(); editable && s.editsList() {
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
// track, it scrolls the list 3 rows, and over a card the grid a card row. The grid scrolls the same
// way over the blank part of the panel around its cards. Each leaves the cursor where it is.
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
		s.playlists.Wheel(key)

		return s.load(), true
	case cardZone:
		s.grid.Wheel(key, s.playlists)

		return s.load(), true
	case view.BackgroundZone:
		if !s.grid.On() {
			return nil, false
		}

		s.grid.Wheel(key, s.playlists)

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
//   - tea.Cmd: the commands for the playlists the grid may now show, or nil.
//   - bool: whether the zone is a card of the grid.
func (s *State) ScrollSideways(tag any, key string) (tea.Cmd, bool) {
	if _, card := tag.(cardZone); !card || s.pickers.Menu() {
		return nil, false
	}

	cmd, _ := s.gridKey(key)

	return cmd, true
}

// ScrollTo shows the window a press or a drag on a scrollbar scrolls to. The window is of
// playlists on the list's or the grid's scrollbar, or of tracks on the open detail's. The cursor
// is left on its row.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the commands for the playlists the list may now show, or nil while a drag moves the thumb.
//   - bool: whether the window is of the view's scrollbar.
func (s *State) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	if s.detail != nil {
		return nil, s.detail.ScrollTo(to)
	}

	if s.grid.ScrollTo(to, s.playlists) {
		return s.playlists.LoadFor(to, s.load), true
	}

	if _, ok := to.ID.(listBar); !ok {
		return nil, false
	}

	s.playlists.ScrollTo(to.First, to.Visible)

	return s.playlists.LoadFor(to, s.load), true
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
