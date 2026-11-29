// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Row is the Row under the cursor of the playlist detail, which the favorite and add to playlist
// keys act on: a favorite of Favorites, a play of Recently played, or a track.
type Row struct {
	// Favorite is the row of Favorites, or nil.
	Favorite *favorites.Favorite
	// Play is the row of Recently played, or nil.
	Play *history.Play
	// Track is the row's track.
	Track catalog.Track
	// Kind is what the row is.
	Kind favorites.Kind
}

// Row returns the row under the cursor.
//
// Returns:
//   - Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (d *Detail) Row() (Row, bool) {
	at := d.list.Pos.Cursor

	if at >= len(d.list.Tracks) {
		return Row{Favorite: nil, Play: nil, Track: catalog.Track{}, Kind: favorites.AnyKind}, false
	}

	row := Row{Favorite: nil, Play: nil, Track: d.list.Tracks[at], Kind: favorites.KindTrack}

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
