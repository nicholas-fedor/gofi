// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// RowZone is a station row of Browse. A click selects the station, and a double-click plays it.
// The wheel moves the cursor.
type RowZone struct {
	// Index is the station's place in the listing.
	Index int
}

// SearchZone is the search field of Browse, which a click puts the focus in.
type SearchZone struct{}

// PickerZone is a filter picker of Browse, or its sort picker, whose menu a click opens.
type PickerZone struct {
	// Picker is the picker.
	Picker Picker
}

// BackZone is the back hint of Browse, which a click goes back to the Radio list with.
type BackZone struct{}

// Click acts on a click of one of Browse's zones:
//   - a row selects its station.
//   - the search field takes the focus, as / does.
//   - a picker opens its menu.
//   - the back hint closes Browse, as esc does.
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
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case RowZone:
		return s.whileShowing(func() tea.Cmd { return s.clickRow(zone.Index) }), true
	case SearchZone:
		return s.whileShowing(func() tea.Cmd {
			cmd, _ := s.Key(keymap.Search)

			return cmd
		}), true
	case PickerZone:
		return s.whileShowing(func() tea.Cmd { return s.openPicker(zone.Picker) }), true
	case BackZone:
		return s.whileShowing(func() tea.Cmd {
			s.Close()

			return nil
		}), true
	default:
		return nil, false
	}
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
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	return s.whileShowing(func() tea.Cmd { return tea.Batch(s.clickRow(zone.Index), s.play()) }), true
}

// Scroll acts on a step of the wheel over a row: it moves the cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, or nil.
//   - bool: whether the zone is one Browse scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	return s.whileShowing(func() tea.Cmd { return s.move(key) }), true
}

// clickRow puts the cursor on a station a click picked, taking the focus from the search field.
//
// Parameters:
//   - index: the station's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, or nil.
func (s *State) clickRow(index int) tea.Cmd {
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
func (s *State) whileShowing(act func() tea.Cmd) tea.Cmd {
	if !s.Showing() {
		return nil
	}

	return act()
}
