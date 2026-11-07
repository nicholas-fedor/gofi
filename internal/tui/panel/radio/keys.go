// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// Key handles a key press of the Radio view. While Browse's search field has the focus, it takes
// every key but ctrl+c, which quits. While a picker's menu of Browse shows, the menu takes every
// key. While Browse shows, esc goes back to the list and Browse takes its own keys. Otherwise the
// list takes its keys:
//   - the list keys move the cursor.
//   - enter plays the station under it.
//   - a adds it to the queue.
//   - ctrl+r loads the stations again.
//   - n, e and i ask the caller to open the Add station dialog, the Edit station dialog of the
//     station under the cursor and the Import M3U/PLS dialog.
//   - b opens Browse in the list's place.
//
// The view takes n, e, i and b even when nothing opens, so n does not skip the track while the
// Radio view shows.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, which the search field takes.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view handled the key. Other keys, such as the playback keys, are left
//     to the caller.
func (s *State) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case s.Typing():
		if key == keymap.Quit {
			return nil, false
		}

		return s.browse.TypeKey(key, text), true
	case s.Menu():
		return s.browse.PickKey(key), true
	case s.browse.Showing():
		if key == keymap.Esc {
			s.browse.Close()

			return nil, true
		}

		return s.browse.Key(key)
	default:
		return s.listKey(key)
	}
}

// askKey handles a key that opens something:
//   - n opens the Add station dialog.
//   - e opens the Edit station dialog of the station under the cursor.
//   - i opens the Import M3U/PLS dialog.
//   - b opens Browse.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that asks, or nil for e on an empty list.
//   - bool: whether the key asks for something.
func (s *State) askKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.New:
		return panel.Ask(panel.AddStationMsg{}), true
	case keymap.Edit:
		focused, ok := s.station()
		if !ok {
			return nil, true
		}

		return panel.Ask(panel.EditStationMsg{
			Name: focused.Name, URL: focused.URL, Genre: focused.Genre, Country: focused.Country,
		}), true
	case keymap.Import:
		listed := s.Stations()
		known := make([]stations.Entry, 0, len(listed))

		for i := range listed {
			known = append(known, stations.Entry{Name: listed[i].Name, URL: listed[i].URL})
		}

		return panel.Ask(panel.ImportStationsMsg{Known: known}), true
	case keymap.Browse:
		if s.browse == nil {
			return nil, true
		}

		return s.browse.Open(), true
	default:
		return nil, false
	}
}

// listKey handles a key press of the Radio view's list, as Key describes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the list handled the key.
func (s *State) listKey(key string) (tea.Cmd, bool) {
	if cmd, ok := s.askKey(key); ok {
		return cmd, true
	}

	switch key {
	case keymap.Enter:
		return s.withStation(play), true
	case keymap.Add:
		return s.withStation(enqueue), true
	case keymap.Refresh:
		return s.list(), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.move(key)

		return nil, true
	}
}

// withStation hands the station under the cursor to fn as a queue item, outside the update loop.
//
// Parameters:
//   - fn: what to do with the station.
//
// Returns:
//   - tea.Cmd: the command, which reports fn's failure, or nil when the list is empty.
func (s *State) withStation(fn action) tea.Cmd {
	if s.pos.Cursor >= len(s.stations) {
		return nil
	}

	item, ctrl := itemOf(&s.stations[s.pos.Cursor]), s.rt.Player

	return s.rt.Call(func(ctx context.Context) error { return fn(ctx, ctrl, &item) })
}
