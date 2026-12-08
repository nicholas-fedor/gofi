// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listBar names the scrollbar of the results in its [scrollbar.Zone].
type listBar struct{}

// foundZone is a station row of Browse. A click selects the station, and a double-click plays it.
// The wheel scrolls the list.
type foundZone struct {
	// Index is the station's place in the listing.
	Index int
}

// searchZone is the search field of Browse, which a click puts the focus in.
type searchZone struct{}

// filterZone is a filter picker of Browse, or its sort picker, whose menu a click opens.
type filterZone struct {
	// Picker is the picker.
	Picker filters.Picker
}

// choiceZone is an entry of the open picker's menu of Browse. A click takes it, as enter does
// with the cursor on it.
type choiceZone struct {
	// Index is the entry's place in the menu.
	Index int
}

// backZone is the back hint of Browse, which a click goes back to the Radio list with.
type backZone struct{}

// Click acts on a click of one of Browse's zones:
//   - a row selects its station.
//   - the search field takes the focus, as / does.
//   - a picker opens its menu.
//   - the "esc back" hint closes Browse, as esc does.
//
// A zone of Browse does nothing once Browse has closed, as a click that arrives late does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, the request for a picker's
//     list, or nil.
//   - bool: whether the zone is Browse's.
func (s *Browser) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case foundZone:
		return s.whileShowing(func() tea.Cmd { return s.clickRow(zone.Index) }), true
	case searchZone:
		return s.whileShowing(func() tea.Cmd {
			cmd, _ := s.Key(keymap.Search)

			return cmd
		}), true
	case filterZone:
		return s.whileShowing(func() tea.Cmd { return s.openMenu(zone.Picker) }), true
	case backZone:
		return s.whileShowing(func() tea.Cmd {
			s.Close()

			return nil
		}), true
	default:
		return nil, false
	}
}

// Context acts on a right click of a station row: it selects the station, as a click does, and
// gives its name and Browse's entries of its context menu: Play and Add to stations.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the station's name and Browse's entries.
//   - tea.Cmd: the commands for the stations the list may now show, or nil.
//   - bool: whether the zone is a loaded station's row while Browse shows.
func (s *Browser) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	zone, ok := tag.(foundZone)
	if !ok || !s.Showing() {
		return view.ContextMenu{}, nil, false
	}

	cmd := s.clickRow(zone.Index)

	found, ok := s.Station()
	if !ok {
		return view.ContextMenu{}, cmd, false
	}

	return view.ContextMenu{Title: found.Name, Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: nil, Label: caption.AddToStationsLabel, Key: keymap.Add},
	}, Places: nil}, cmd, true
}

// CursorZone returns the tag of the row of the station under the cursor, whose menu the menu key
// opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *Browser) CursorZone() any {
	if _, ok := s.Station(); !ok {
		return nil
	}

	return foundZone{Index: s.results.Cursor()}
}

// DoubleClick acts on a double-click of a row: it selects the station and plays it, as enter
// does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the commands of the selection and the play, or nil.
//   - bool: whether the zone is one Browse opens.
func (s *Browser) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(foundZone)
	if !ok {
		return nil, false
	}

	return s.whileShowing(func() tea.Cmd { return tea.Batch(s.clickRow(zone.Index), s.play()) }), true
}

// Scroll acts on a step of the wheel over a row: it scrolls the list 3 rows and leaves the cursor
// on its station.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, or nil.
//   - bool: whether the zone is one Browse scrolls.
func (s *Browser) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(foundZone); !ok {
		return nil, false
	}

	return s.whileShowing(func() tea.Cmd {
		s.results.Wheel(key)

		return s.fetch()
	}), true
}

// ScrollTo shows the window that a press or a drag on the results' scrollbar selects. The cursor
// stays on its station.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, or nil while a drag moves the thumb.
//   - bool: whether the scrollbar is the results'.
func (s *Browser) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	if _, ok := to.ID.(listBar); !ok {
		return nil, false
	}

	s.results.ScrollTo(to.First, to.Visible)

	return s.results.LoadFor(to, s.fetch), true
}

// MenuClick acts on a click while a picker's menu shows. An entry takes its choice, a click in the
// menu's box does nothing, and a click anywhere else closes the menu.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: the command the choice starts, or nil.
func (s *Browser) MenuClick(tag any) tea.Cmd {
	switch zone := tag.(type) {
	case choiceZone:
		return s.pick(zone.Index)
	case menu.BoxZone:
		return nil
	default:
		s.ClosePicker()

		return nil
	}
}

// MenuHover puts the cursor of the open picker's menu on the choice the pointer is over. A zone
// that is no choice of the menu leaves the cursor where it is.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (s *Browser) MenuHover(tag any) {
	if zone, ok := tag.(choiceZone); ok {
		s.filters.Point(zone.Index)
	}
}

// MenuScroll moves the cursor of the open picker's menu for a step of the wheel over the menu, as
// the arrow keys do. A step elsewhere does nothing.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, as a step starts no command.
func (s *Browser) MenuScroll(tag any, key string) tea.Cmd {
	switch tag.(type) {
	case choiceZone, menu.BoxZone:
		return s.PickKey(key)
	default:
		return nil
	}
}

// clickRow puts the cursor on a station a click picked, taking the focus from the search field.
//
// Parameters:
//   - index: the station's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, or nil.
func (s *Browser) clickRow(index int) tea.Cmd {
	s.typing = false

	return s.point(index)
}

// whileShowing runs what a zone does while Browse shows.
//
// Parameters:
//   - act: what the zone does.
//
// Returns:
//   - tea.Cmd: the command act returns, or nil once Browse has closed.
func (s *Browser) whileShowing(act func() tea.Cmd) tea.Cmd {
	if !s.Showing() {
		return nil
	}

	return act()
}
