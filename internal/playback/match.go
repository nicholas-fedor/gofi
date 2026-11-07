// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import "github.com/nicholas-fedor/gofi/internal/catalog"

// IsTrack reports whether the item is a track: the same ref from the same source. A track two
// sources hold is the item only in the source it plays from. The zero item is no track.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether the item plays the track.
func (i *Item) IsTrack(track *catalog.Track) bool {
	return i.Ref != "" && i.Source == track.Source && i.Ref == track.Ref
}

// IsOfAlbum reports whether the item comes from an album: the album's source, title and artist.
// An album two sources hold has the item only in the source it plays from.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether the item plays from the album.
func (i *Item) IsOfAlbum(album *catalog.Album) bool {
	return i.Source == album.Source && i.Album == album.Title && i.Artist == album.Artist
}

// IsFrom reports whether the item was queued from a list, such as a playlist, which the list's
// views mark while it plays. An item queued from no list is from none.
//
// Parameters:
//   - origin: the list, as its source's key and its ref.
//
// Returns:
//   - bool: whether the item names the list as where it was queued from.
func (i *Item) IsFrom(origin catalog.Origin) bool {
	return i.From.Ref != "" && i.From == origin
}

// QueueFrom returns the queue that plays a list from one of its rows. The queue holds the items
// of the rows that can play, in order. QueueFrom also returns where the row at from lands among
// them. When that row cannot play, the first row after it that can play lands there instead.
//
// Parameters:
//   - count: how many rows the list has.
//   - item: the queue item of the row at a place, and whether it can play.
//   - from: the row to play from.
//
// Returns:
//   - []Item: the items that can play.
//   - int: the index of the item to play first, len of the items when no row from from on can
//     play.
func QueueFrom(count int, item func(at int) (Item, bool), from int) ([]Item, int) {
	items := make([]Item, 0, count)
	start := -1

	for at := range count {
		next, ok := item(at)
		if !ok {
			continue
		}

		if at >= from && start < 0 {
			start = len(items)
		}

		items = append(items, next)
	}

	if start < 0 {
		start = len(items)
	}

	return items, start
}
