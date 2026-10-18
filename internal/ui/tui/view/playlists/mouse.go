// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// RowZone is a row of the Playlists list. A click selects it, a double-click opens it, and the
// wheel moves the cursor.
type RowZone struct {
	// Index is the playlist's place in the listing.
	Index int
}

// CardZone is a card of the Playlists grid. A click selects it, a double-click opens it, and the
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

// Click acts on a click of one of the view's zones: a row or a card selects its playlist, and a
// button shows the list or the grid, as the view toggle key does when the other one shows. While
// the detail shows, a click on its zones acts on it: a row selects its track, Play and Shuffle
// play the playlist from its first track that can play, Shuffle with shuffle turned on first, Add
// to queue adds the playlist, as A does, and the back hint goes back to the list, as esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if s.detail != nil {
		return s.detailClick(tag)
	}

	switch zone := tag.(type) {
	case RowZone:
		return s.pointRow(zone.Index), true
	case CardZone:
		return s.fetch(s.grid.Point(s.playlists, &s.list, zone.Index)), true
	case ToggleZone:
		if s.grid.On() == zone.Grid {
			return nil, true
		}

		cmd, _ := s.GridKey(albumsview.ViewToggleKey)

		return cmd, true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a row or a card, which selects the playlist and opens its
// detail, as enter does, or of a track of the detail, which selects it and plays from it.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if s.detail != nil {
		zone, ok := tag.(albumdetail.RowZone)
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
		return tea.Batch(s.fetch(s.grid.Point(s.playlists, &s.list, zone.Index)), s.openDetail()), true
	default:
		return nil, false
	}
}

// Scroll acts on a step of the wheel over a row, which moves the cursor as the arrow keys do, or
// a card, which moves it a card row, or a track of the detail.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the playlists the view may now show, or nil.
//   - bool: whether the zone is one the view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if s.detail != nil {
		if _, ok := tag.(albumdetail.RowZone); !ok {
			return nil, false
		}

		s.detail.list.Move(key)

		return nil, true
	}

	switch tag.(type) {
	case RowZone:
		return s.Key(key)
	case CardZone:
		cmd, _ := s.GridKey(key)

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
	detail := s.detail

	switch zone := tag.(type) {
	case albumdetail.RowZone:
		detail.list.Point(zone.Index)

		return nil, true
	case albumdetail.PlayZone:
		if len(detail.list.Tracks) == 0 {
			return nil, true
		}

		return zone.Play(s.deps.Call, s.deps.Ctrl, detail.queue()), true
	case albumdetail.AddZone:
		return detail.addAlbum(), true
	case albumdetail.BackZone:
		return albumdetail.Back, true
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
	s.list.Point(index, s.rows, s.playlists.Bound())
	s.follow()

	return s.Load()
}
