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
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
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

// TrackRows returns the rows of tracks, such as the tracks the user picked, which the shared keys
// act on.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []Row: a track's row for each, in order, or nil for no tracks.
func TrackRows(tracks []catalog.Track) []Row {
	if len(tracks) == 0 {
		return nil
	}

	rows := make([]Row, 0, len(tracks))
	for _, track := range tracks {
		row := RowOf(favorites.KindTrack)

		row.Track = track
		rows = append(rows, row)
	}

	return rows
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

// PlayingRow returns the row of what plays, which the keys that act on it take.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - Row: the current item's row.
//   - bool: whether an item is current.
func PlayingRow(st *playback.State) (Row, bool) {
	item, _ := st.CurrentItem()
	if item.Source == "" {
		return Row{}, false
	}

	return ItemRow(&item), true
}

// CopyEntry returns the Copy entry of the row's context menu, which copies:
//   - a track's or an album's artist and title, as Artist - Title, or its title alone without an
//     artist.
//   - an artist's name.
//   - as Copy address, the stream address of a station the user added, one Browse found or a
//     queued one.
//
// A favorite or a play of a station keeps no address, so it has no entry.
//
// Returns:
//   - menu.ContextItem: the entry.
//   - bool: whether the row has something to copy.
func (r *Row) CopyEntry() (menu.ContextItem, bool) {
	var address string

	switch {
	case r.Station != nil:
		address = r.Station.URL
	case r.Found != nil:
		address = r.Found.URL
	case r.Item != nil && r.Kind == favorites.KindStation:
		address = r.Item.Ref
	case r.Kind == favorites.KindStation:
		return menu.ContextItem{Ask: nil, Label: "", Key: ""}, false
	default:
		text := r.Title()
		if artist := r.artist(); artist != "" && text != "" && r.Kind != favorites.KindArtist {
			text = artist + " - " + text
		}

		return menu.ContextItem{Ask: ask.CopyMsg{Text: text}, Label: caption.CopyLabel, Key: ""}, text != ""
	}

	return CopyAddressEntry(address), address != ""
}

// Song returns the track a track's row holds: its track, or its queue item as a track of the
// item's source.
//
// Returns:
//   - catalog.Track: the track.
//   - bool: whether the row is a track with a ref.
func (r *Row) Song() (catalog.Track, bool) {
	track := r.Track
	if r.Item != nil {
		track = library.Track(r.Item)
	}

	return track, r.Kind == favorites.KindTrack && track.Ref != ""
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

// artist returns the artist a track's or an album's row names.
//
// Returns:
//   - string: the artist, or "" when the row names none.
func (r *Row) artist() string {
	switch {
	case r.Favorite != nil:
		return r.Favorite.Artist
	case r.Play != nil:
		return r.Play.Artist
	case r.Item != nil:
		return r.Item.Artist
	case r.Kind == favorites.KindAlbum:
		return r.Album.Artist
	default:
		return r.Track.Artist
	}
}
