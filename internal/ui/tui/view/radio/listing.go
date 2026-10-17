// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"slices"
)

// Cursor returns where the cursor is in the list.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor() int {
	return s.pos.Cursor
}

// FavoriteStreams returns the stream addresses of the favorite stations, which Browse marks.
//
// Returns:
//   - map[string]bool: true for each favorite station's stream address.
func (s *State) FavoriteStreams() map[string]bool {
	streams := make(map[string]bool, len(s.stations))

	for i := range s.stations {
		if s.stations[i].Favorite {
			streams[s.stations[i].URL] = true
		}
	}

	return streams
}

// Focused returns the station under the cursor.
//
// Returns:
//   - Station: the station.
//   - bool: whether the cursor is on a station.
func (s *State) Focused() (Station, bool) {
	if s.pos.Cursor >= len(s.stations) {
		return Station{}, false
	}

	return s.stations[s.pos.Cursor], true
}

// Loaded reports whether the stations have arrived, or failed to.
//
// Returns:
//   - bool: whether a listing has landed.
func (s *State) Loaded() bool {
	return s.loaded
}

// Stations returns the stations the view lists.
//
// Returns:
//   - []Station: the stations, in display order.
func (s *State) Stations() []Station {
	return slices.Clone(s.stations)
}
