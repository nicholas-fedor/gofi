// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Keys of the Radio view, from the keymap board.
const (
	// AddStationKey opens the Add station dialog.
	AddStationKey = "n"
	// EditStationKey opens the Edit station dialog of the station under the cursor.
	EditStationKey = "e"
	// ImportKey opens the Import M3U/PLS dialog.
	ImportKey = "i"
	// BrowseKey opens Browse, which finds stations in radio-browser.info.
	BrowseKey = "b"
	// queueKey adds the station under the cursor to the queue.
	queueKey = "a"
)

// Key handles a key press of the Radio view's list:
//   - the list keys move the cursor.
//   - enter plays the station under it.
//   - a adds it to the queue.
//   - ctrl+r loads the stations again.
//   - n, e, i and b ask the caller to open the Add station dialog, the Edit station dialog of
//     the station under the cursor, the Import M3U/PLS dialog and Browse.
//
// The view takes n, e, i and b even when nothing opens, so n does not skip the track while the
// Radio view shows.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view handled the key. Other keys, such as the playback keys, are left
//     to the caller.
func (s *State) Key(key string) (tea.Cmd, bool) {
	if cmd, ok := s.askKey(key); ok {
		return cmd, true
	}

	switch key {
	case keymap.Enter:
		return s.withStation(play), true
	case queueKey:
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

// askKey handles a key that asks the caller to open something:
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
	case AddStationKey:
		return ask(AddStationAskMsg{}), true
	case EditStationKey:
		focused, ok := s.Focused()
		if !ok {
			return nil, true
		}

		return ask(EditStationAskMsg{Station: focused}), true
	case ImportKey:
		return ask(ImportAskMsg{Stations: s.Stations()}), true
	case BrowseKey:
		return ask(BrowseAskMsg{}), true
	default:
		return nil, false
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

	item, ctrl := itemOf(&s.stations[s.pos.Cursor]), s.deps.Ctrl

	return s.deps.Call(func(ctx context.Context) error { return fn(ctx, ctrl, &item) })
}

// ask returns the command that hands the caller a message asking it to open something.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command, which delivers msg.
func ask(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}
