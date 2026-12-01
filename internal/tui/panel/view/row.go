// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"cmp"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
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

// PlayEntries returns the entries a track's context menu takes from a list where enter plays the
// track and a adds it: Play and Add to queue.
//
// Returns:
//   - []menu.ContextItem: the entries.
func PlayEntries() []menu.ContextItem {
	return []menu.ContextItem{
		{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
	}
}

// TrackEntries returns the entries a track's context menu takes from a list of tracks where A also
// adds the track's album: the [PlayEntries], then Add album.
//
// Returns:
//   - []menu.ContextItem: the entries.
func TrackEntries() []menu.ContextItem {
	return append(PlayEntries(), menu.ContextItem{Ask: nil, Label: caption.AddAlbumLabel, Key: keymap.AddAlbum})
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

// Subject returns what the row's favorite is made of. A play becomes its queue item, which keeps
// the play's Ref, so a station's play still names the station by its ID. A station Browse found
// has no subject of its own, so its subject holds the row's kind alone.
//
// Returns:
//   - favorites.Subject: the subject.
func (r *Row) Subject() favorites.Subject {
	var play *queue.Item

	if r.Play != nil {
		item := library.PlayItem(r.Play)

		play = &item
	}

	return favorites.Subject{
		Favorite: r.Favorite, Play: play, Item: r.Item, Station: r.Station, Artist: r.Artist, Album: r.Album,
		Track: r.Track, Kind: r.Kind,
	}
}

// Title returns what the row names, as its context menu's title shows it: a track's or an
// album's title, an artist's name, a station's name, or a queue item's, a favorite's or a play's
// title.
//
// Returns:
//   - string: the title, or "" for a row that holds nothing.
func (r *Row) Title() string {
	switch {
	case r.Favorite != nil:
		return r.Favorite.Title
	case r.Play != nil:
		return r.Play.Title
	case r.Item != nil:
		return r.Item.Title
	case r.Station != nil:
		return r.Station.Name
	case r.Found != nil:
		return r.Found.Name
	default:
		return cmp.Or(r.Track.Title, r.Album.Title, r.Artist.Name)
	}
}
