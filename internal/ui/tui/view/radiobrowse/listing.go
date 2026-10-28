// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// Picking reports whether a picker's menu shows. A nil Browse, as a model without a directory
// leaves it, shows none.
//
// Returns:
//   - bool: whether the menu shows.
func (s *State) Picking() bool {
	return s.Showing() && s.picker.open
}

// Showing reports whether Browse shows in the Radio list's place. A nil Browse, as a model
// without a directory leaves it, never shows.
//
// Returns:
//   - bool: whether Browse shows.
func (s *State) Showing() bool {
	return s != nil && s.shown
}

// Station returns the station under the cursor.
//
// Returns:
//   - directory.Station: the station.
//   - bool: whether a loaded station is under the cursor.
func (s *State) Station() (directory.Station, bool) {
	return s.results.Row(s.pos.Cursor)
}

// Typing reports whether Browse shows with the focus in its search field.
//
// Returns:
//   - bool: whether the field takes the keys.
func (s *State) Typing() bool {
	return s.Showing() && s.typing
}
