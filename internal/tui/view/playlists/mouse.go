// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// RowZone is a row of the Playlists list. A click selects it and a double-click opens it. The
// wheel moves the cursor.
type RowZone struct {
	// Index is the playlist's place in the listing.
	Index int
}

// CardZone is a card of the Playlists grid. A click selects it and a double-click opens it. The
// wheel moves the cursor a card row.
type CardZone struct {
	// Index is the playlist's place in the listing.
	Index int
}

// ToggleZone is a button of the List and Grid toggle in the Playlists panel's top border.
type ToggleZone struct {
	// Grid reports whether the button shows the grid rather than the list.
	Grid bool
}

// Click acts on a click of one of the view's zones. A click on the source picker opens the source
// menu, which takes every click while it shows. A row or a card selects its playlist. A
// button shows the list or the grid, as the view toggle key does when the other one shows. While
// the detail shows, a click on its zones acts on it. A row selects its track. Play and Shuffle
// play the playlist from its first track that can play, and Shuffle turns shuffle on first. Add
// to queue adds the playlist, as A does. The back hint closes the detail, as esc does.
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
		return s.detailClick(tag)
	}

	switch zone := tag.(type) {
	case RowZone:
		return s.pointRow(zone.Index), true
	case CardZone:
		s.grid.Point(s.playlists, zone.Index)

		return s.Load(), true
	case ToggleZone:
		if s.grid.On() == zone.Grid {
			return nil, true
		}

		cmd, _ := s.gridKey(keymap.ViewToggle)

		return cmd, true
	default:
		return nil, false
	}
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
		zone, ok := tag.(detail.RowZone)
		if !ok {
			return nil, false
		}

		s.detail.list.Point(zone.Index)

		return s.detail.play(), true
	}

	switch zone := tag.(type) {
	case RowZone:
		return tea.Batch(s.pointRow(zone.Index), s.openDetail()), true
	case CardZone:
		s.grid.Point(s.playlists, zone.Index)

		return tea.Batch(s.Load(), s.openDetail()), true
	default:
		return nil, false
	}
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
		if _, ok := tag.(detail.RowZone); !ok {
			return nil, false
		}

		s.detail.list.Move(key)

		return nil, true
	}

	switch tag.(type) {
	case RowZone:
		return s.listingKey(key)
	case CardZone:
		cmd, _ := s.gridKey(key)

		return cmd, true
	default:
		return nil, false
	}
}

// detailClick acts on a click of one of the detail's zones.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the detail's.
func (s *State) detailClick(tag any) (tea.Cmd, bool) {
	open := s.detail

	switch zone := tag.(type) {
	case detail.RowZone:
		open.list.Point(zone.Index)

		return nil, true
	case detail.PlayZone:
		if len(open.list.Tracks) == 0 {
			return nil, true
		}

		return detail.Play(zone, s.rt.Call, s.rt.Player, open.queue()), true
	case detail.AddZone:
		return open.addAlbum(), true
	case detail.BackZone:
		s.Close()

		return nil, true
	default:
		return nil, false
	}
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

	return s.Load()
}
