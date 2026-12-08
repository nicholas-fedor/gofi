// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// rowZone is a station row of the Radio view. A click selects the station, and a double-click
// plays it. The wheel scrolls the list.
type rowZone struct {
	// Index is the station's place in the list.
	Index int
}

// buttonZone is a button in the Radio panel's top border, which does what its key does.
type buttonZone struct {
	// Key is the Radio view's key the button stands for.
	Key string
}

// listBar names the scrollbar of the station list in its [scrollbar.Zone].
type listBar struct{}

// Click acts on a click of one of the Radio view's zones. While a picker's menu of Browse shows,
// the menu takes every click. A row selects its station, keeping the stations that show where
// they are. A button does what its key does. A zone of Browse acts on Browse.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if s.Menu() {
		return s.browse.MenuClick(tag), true
	}

	switch zone := tag.(type) {
	case rowZone:
		s.pos.Point(zone.Index, s.listRows(), len(s.stations))

		return nil, true
	case buttonZone:
		cmd, _ := s.Key(zone.Key, "")

		return cmd, true
	default:
		if s.browse == nil {
			return nil, false
		}

		return s.browse.Click(tag)
	}
}

// Hover puts the cursor of Browse's open menu on the choice the pointer is over.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (s *State) Hover(tag any) {
	if s.Menu() {
		s.browse.MenuHover(tag)
	}
}

// Context acts on a right click of a station: it selects the station, as a click does, and gives
// its name and the entries of its context menu. A station the user added takes Play, Add to queue
// and Edit…, whose dialog also removes it. While Browse shows, a station it found takes Browse's
// entries. Either takes Favorite, or Unfavorite on a favorite, while gofi keeps favorites.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the station's name and the view's own entries of its menu.
//   - tea.Cmd: what selecting the station started, or nil.
//   - bool: whether the zone is a station's row.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if s.Menu() {
		return view.ContextMenu{}, nil, false
	}

	if s.browse.Showing() {
		own, cmd, ok := s.browse.Context(tag)
		if !ok {
			return own, cmd, false
		}

		found, _ := s.browse.Station()

		own.Entries = append(own.Entries, s.favoriteEntry(found.StreamURL())...)

		return own, cmd, true
	}

	if _, ok := tag.(view.BackgroundZone); ok {
		return s.background(), nil, true
	}

	zone, ok := tag.(rowZone)
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	s.pos.Point(zone.Index, s.listRows(), len(s.stations))

	listed, ok := s.station()
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	entries := append([]menu.ContextItem{
		{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
		{Ask: nil, Label: caption.EditLabel, Key: keymap.Edit},
	}, s.favoriteEntry(listed.URL)...)

	return view.ContextMenu{Title: listed.Name, Entries: entries, Places: nil}, nil, true
}

// CursorZone returns the tag of the row of the station under the cursor, whose menu the menu key
// opens, of Browse while it shows.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if s.browse.Showing() {
		return s.browse.CursorZone()
	}

	if _, ok := s.station(); !ok {
		return nil
	}

	return rowZone{Index: s.pos.Cursor}
}

// DoubleClick acts on a double-click of a row: it selects the station and plays it, as enter
// does. A double-click of a station Browse found plays it. While a picker's menu of Browse shows,
// a double-click does nothing.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if s.Menu() {
		return nil, true
	}

	if _, ok := tag.(rowZone); !ok {
		if s.browse == nil {
			return nil, false
		}

		return s.browse.DoubleClick(tag)
	}

	s.Click(tag)

	return s.withStation(play), true
}

// Scroll acts on a step of the wheel over a row: it scrolls the list 3 rows and leaves the cursor on
// its station. Over a picker's open menu of Browse, it moves the menu's cursor.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if s.Menu() {
		return s.browse.MenuScroll(tag, key), true
	}

	if _, ok := tag.(rowZone); !ok {
		if s.browse == nil {
			return nil, false
		}

		return s.browse.Scroll(tag, key)
	}

	s.pos.Wheel(key, s.listRows(), len(s.stations))

	return nil, true
}

// ScrollTo shows the window a press or a drag on a scrollbar asks for: of the stations, or of
// Browse's results while Browse shows. The cursor stays on its station.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the commands for the stations Browse may now show, or nil.
//   - bool: whether the scrollbar is one of the view's.
func (s *State) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	if s.browse != nil && s.browse.Showing() {
		return s.browse.ScrollTo(to)
	}

	if _, ok := to.ID.(listBar); !ok {
		return nil, false
	}

	s.pos.ScrollTo(to.First, to.Visible, len(s.stations))

	return nil, true
}

// favoriteEntry returns a station's Favorite entry, which reads Unfavorite when one of the favorite
// stations streams from the same address, and presses the favorite key on the station under the
// cursor.
//
// Parameters:
//   - stream: the station's stream address.
//
// Returns:
//   - []menu.ContextItem: the entry, or none while gofi keeps no favorites.
func (s *State) favoriteEntry(stream string) []menu.ContextItem {
	if s.deps.Favorites == nil {
		return nil
	}

	label := caption.FavoriteLabel
	if s.favoriteStreams()[stream] {
		label = caption.UnfavoriteLabel
	}

	return []menu.ContextItem{{Ask: nil, Label: label, Key: keymap.Favorite}}
}

// background returns the Radio view's own menu, for a right click where no station lies: Add
// station…, Import M3U/PLS…, Browse where the view has the directory, and Refresh.
//
// Returns:
//   - view.ContextMenu: the menu.
func (s *State) background() view.ContextMenu {
	entries := []menu.ContextItem{
		{Ask: nil, Label: caption.AddStationLabel, Key: keymap.New},
		{Ask: nil, Label: caption.ImportStationsLabel, Key: keymap.Import},
	}

	if s.browse != nil {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.BrowseLabel, Key: keymap.Browse})
	}

	entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.RefreshLabel, Key: keymap.Refresh})

	return view.ContextMenu{Title: title, Entries: entries, Places: nil}
}
