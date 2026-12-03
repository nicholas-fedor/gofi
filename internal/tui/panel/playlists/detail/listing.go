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
	at := d.list.Pos.Cursor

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
