// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Focused returns the row under the cursor, which the shared keys act on: a favorite of Favorites,
// a play of Recently played, or a track.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (d *Detail) Focused() (view.Row, bool) {
	return d.rowAt(d.list.Pos.Cursor)
}

// Picked returns the rows the user picked, in the list's order, which the shared keys act on.
//
// Returns:
//   - []view.Row: the rows, or nil while none is picked.
func (d *Detail) Picked() []view.Row {
	var rows []view.Row

	for _, at := range d.list.PickedPlaces() {
		if row, ok := d.rowAt(at); ok {
			rows = append(rows, row)
		}
	}

	return rows
}

// rowAt returns the row at a place in the list: a favorite of Favorites, a play of Recently
// played, or a track.
//
// Parameters:
//   - at: the place.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether a row has loaded there.
func (d *Detail) rowAt(at int) (view.Row, bool) {
	if at >= len(d.list.Tracks) {
		return view.Row{}, false
	}

	row := view.RowOf(favorites.KindTrack)

	row.Track = d.list.Tracks[at]

	switch d.builtin() {
	case library.FavoritesRef:
		if at < len(d.favorites) {
			row.Favorite, row.Kind = &d.favorites[at], d.favorites[at].Kind
		}
	case library.RecentRef:
		if at < len(d.plays.Plays) {
			row.Play = &d.plays.Plays[at]
			if row.Play.Source == source.RadioKey {
				row.Kind = favorites.KindStation
			}
		}
	default:
		// The row is a track of the playlist.
	}

	return row, true
}
