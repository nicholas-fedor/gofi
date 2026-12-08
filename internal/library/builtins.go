// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// OpenList is a playlist a detail shows with the rows it has loaded, which says what each row
// queues. It is one of three lists:
//   - one of gofi's built-in lists, Favorites or Recently played, whose rows are its favorites or
//     its plays.
//   - one of gofi's own playlists, whose rows are its entries.
//   - a playlist of a source, whose rows are its tracks.
type OpenList struct {
	// Origin is where the list's rows are queued from: the key of the playlist's source and its
	// Ref.
	Origin catalog.Origin
	// Gone reports which tracks their source found cannot play, or is nil.
	Gone func(key, ref string) catalog.Availability
	// Ref names which of gofi's built-in lists the list is: [FavoritesRef], [RecentRef], or "" for
	// any other playlist.
	Ref string
	// Tracks are the list's tracks, one per row, in list order.
	Tracks []catalog.Track
	// Entries are the entries of one of gofi's own playlists, one per row, each with whether it
	// can still play, or nil for any other list.
	Entries []playlists.Entry
	// Favorites are the rows of the Favorites list, one favorite per row, or nil for any other list.
	Favorites []favorites.Favorite
	// Played are the plays Recently played lists, one per row, with whether each can still play,
	// or none for any other list.
	Played Plays
}

// Item returns the queue item of the row at a place, for a row that can play. The item of a row
// of a built-in list or of a playlist of a source records the list as where it was queued from.
// An entry of one of gofi's own playlists is its own item, as it is.
//
// Parameters:
//   - at: the row's place.
//
// Returns:
//   - queue.Item: the item.
//   - bool: whether the row can play.
func (o *OpenList) Item(at int) (queue.Item, bool) {
	if !o.plays(at) {
		return queue.Item{}, false
	}

	if o.Ref == "" && o.Entries != nil {
		return o.Entries[at].Item, true
	}

	item := queue.ItemOf(o.Tracks[at])

	item.From = o.Origin

	return item, true
}

// Queue returns the queue that plays the list's rows from one of them, as [queue.From] makes it.
// It holds the items of the rows that can play, as [OpenList.Item] gives them.
//
// Parameters:
//   - from: the row to play from.
//
// Returns:
//   - []queue.Item: the items that can play.
//   - int: the index of the item to play first, or the number of items when neither the row to
//     play from nor any row after it can play.
func (o *OpenList) Queue(from int) ([]queue.Item, int) {
	rows := len(o.Tracks)
	if o.Ref == "" && o.Entries != nil {
		rows = len(o.Entries)
	}

	return queue.From(rows, o.Item, from)
}

// builtinPlays reports whether the row of Favorites or Recently played at a place is a track that
// can still play.
//
// Parameters:
//   - at: the row's place.
//
// Returns:
//   - bool: whether it is.
func (o *OpenList) builtinPlays(at int) bool {
	if at < 0 || at >= len(o.Tracks) {
		return false
	}

	switch o.Ref {
	case FavoritesRef:
		return at < len(o.Favorites) && o.Favorites[at].Kind == favorites.KindTrack &&
			o.Favorites[at].Availability == availability.Available
	case RecentRef:
		return o.playPlays(at)
	default:
		return false
	}
}

// playPlays reports whether the play of Recently played at a place is of a track that can still
// play.
//
// Parameters:
//   - at: the play's place.
//
// Returns:
//   - bool: whether it is.
func (o *OpenList) playPlays(at int) bool {
	if at >= len(o.Played.Plays) || at >= len(o.Played.Found) {
		return false
	}

	return o.Played.Plays[at].Source != source.RadioKey && o.Played.Found[at] == availability.Available
}

// plays reports whether the row at a place can play:
//   - a row of Favorites that is a track that can still play.
//   - a row of Recently played that is a play of a track that can still play.
//   - an entry of one of gofi's own playlists that can still play.
//   - a track of a playlist of a source that its source does not know to be unavailable.
//
// Parameters:
//   - at: the row's place.
//
// Returns:
//   - bool: whether it can.
func (o *OpenList) plays(at int) bool {
	if o.Ref != "" {
		return o.builtinPlays(at)
	}

	if o.Entries != nil {
		return at >= 0 && at < len(o.Entries) && o.Entries[at].Availability == availability.Available
	}

	return at >= 0 && at < len(o.Tracks) && !IsGone(o.Gone, &o.Tracks[at])
}

// OriginOf returns the origin of the items a playlist's row queues.
//
// Parameters:
//   - playlist: the playlist's row.
//
// Returns:
//   - catalog.Origin: the key of the playlist's source and its Ref.
func OriginOf(playlist *catalog.Album) catalog.Origin {
	return catalog.Origin{Source: playlist.Source, Ref: playlist.Ref}
}

// AvailabilityOf returns how much of a track its source lets gofi play, through gone when there
// is one.
//
// Parameters:
//   - gone: the check, or nil for none.
//   - track: the track.
//
// Returns:
//   - catalog.Availability: [catalog.Available] without a check.
func AvailabilityOf(gone func(key, ref string) catalog.Availability, track *catalog.Track) catalog.Availability {
	if gone == nil {
		return catalog.Available
	}

	return gone(track.Source, track.Ref)
}

// IsGone reports whether a track is known not to play in full, through gone when there is one.
//
// Parameters:
//   - gone: the check, or nil for none.
//   - track: the track.
//
// Returns:
//   - bool: whether it is held back.
func IsGone(gone func(key, ref string) catalog.Availability, track *catalog.Track) bool {
	return AvailabilityOf(gone, track) != catalog.Available
}
