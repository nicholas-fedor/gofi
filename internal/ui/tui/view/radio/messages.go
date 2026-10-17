// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
)

// AddStationAskMsg asks the caller to open the Add station dialog.
type AddStationAskMsg struct{}

// EditStationAskMsg asks the caller to open the Edit station dialog of a station.
type EditStationAskMsg struct {
	// Station is the station to edit.
	Station Station
}

// ImportAskMsg asks the caller to open the Import M3U/PLS dialog, which knows the stations the
// view lists.
type ImportAskMsg struct {
	// Stations are the stations the view lists.
	Stations []Station
}

// BrowseAskMsg asks the caller to open Browse in the Radio list's place.
type BrowseAskMsg struct{}

// stationsMsg delivers the stations, or why they could not be loaded.
type stationsMsg struct {
	// err is why the stations could not be loaded, or nil.
	err error
	// stations are the stations, in display order.
	stations []Station
}

// Update handles the messages of the Radio view: the stations, which arrive whether the view
// shows or not. A failure to list them is logged.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, as the stations start no command.
//   - bool: whether the message was the Radio view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	listed, ok := msg.(stationsMsg)
	if !ok {
		return nil, false
	}

	if listed.err != nil {
		s.deps.Log.Warn().Err(listed.err).Msg("could not list the radio stations")
	}

	s.land(&listed)

	return nil, true
}

// land takes in the stations, or why they could not be loaded, and keeps the cursor on the
// station it was on, or on a station when that one is gone.
//
// Parameters:
//   - msg: the stations or the failure.
func (s *State) land(msg *stationsMsg) {
	s.loaded, s.err = true, msg.err

	if msg.err != nil {
		return
	}

	// The cursor stays on its station, which a change to the favorites may move.
	if s.pos.Cursor < len(s.stations) {
		url := s.stations[s.pos.Cursor].URL

		at := slices.IndexFunc(msg.stations, func(station Station) bool { return station.URL == url })
		if at >= 0 {
			s.pos.Cursor = at
		}
	}

	s.stations = slices.Clone(msg.stations)
	s.move("")
}

// list asks for the stations, outside the update loop.
//
// Returns:
//   - tea.Cmd: the command, which delivers a stationsMsg.
func (s *State) list() tea.Cmd {
	listed := s.deps.Stations

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := listed(ctx)
		if err != nil {
			err = fmt.Errorf("load stations: %w", err)
		}

		return stationsMsg{err: err, stations: found}
	})
}
