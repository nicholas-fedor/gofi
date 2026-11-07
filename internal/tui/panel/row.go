// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Row is the row under a view's cursor, which the TUI's shared keys act on, such as the favorite
// key and the add-to key. Kind says what the row is. Exactly one of the other fields holds it.
type Row struct {
	// Favorite is the row's favorite, for a row of Favorites.
	Favorite *favorites.Favorite
	// Play is the row's play, for a row of Recently played.
	Play *history.Play
	// Item is the row's queue item, for a queue entry or what plays.
	Item *queue.Item
	// Station is the row's station, for a station the user added.
	Station *stations.Station
	// Found is the row's station, for a station the radio directory lists, which gofi keeps once
	// the favorite key marks it.
	Found *directory.Station
	// Artist is the row's artist.
	Artist catalog.Artist
	// Album is the row's album.
	Album catalog.Album
	// Track is the row's track.
	Track catalog.Track
	// Kind is what the row is.
	Kind favorites.Kind
}

// RowOf returns a row of a kind with no value yet.
//
// Parameters:
//   - kind: what the row is.
//
// Returns:
//   - Row: the row.
func RowOf(kind favorites.Kind) Row {
	return Row{
		Favorite: nil, Play: nil, Item: nil, Station: nil, Found: nil, Artist: catalog.Artist{}, Album: catalog.Album{},
		Track: catalog.Track{}, Kind: kind,
	}
}

// ItemRow returns the row of a queue item: a station's, or a track's.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - Row: the row.
func ItemRow(item *queue.Item) Row {
	kind := favorites.KindTrack
	if stations.IsStation(item) {
		kind = favorites.KindStation
	}

	row := RowOf(kind)

	row.Item = new(*item)

	return row
}
