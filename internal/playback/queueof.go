// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// QueueOf returns the queue items that play an album's tracks, in album order. Each item knows
// where it sits on the album, which the Now playing view shows. It knows its number and how many
// tracks its disc holds. On an album of several discs, it also knows its disc. The album detail
// numbers such a track 2-3, and the item counts discs from 1 as the detail does. A disc's count
// is the larger of the tracks listed on it and the highest number on it. So a disc whose listing
// leaves out a track the source cannot open never counts fewer tracks than its last number.
//
// Parameters:
//   - tracks: the album's tracks, in disc and track order.
//
// Returns:
//   - []Item: one item per track.
func QueueOf(tracks []catalog.Track) []Item {
	discs := slices.ContainsFunc(tracks, func(track catalog.Track) bool { return track.Disc > 1 })
	counts := make(map[int]int)
	listed := make(map[int]int)

	for i := range tracks {
		disc := max(tracks[i].Disc, 1)

		listed[disc]++

		counts[disc] = max(counts[disc], listed[disc], tracks[i].Number)
	}

	items := make([]Item, 0, len(tracks))

	for i := range tracks {
		item, disc := ItemOf(tracks[i]), max(tracks[i].Disc, 1)

		item.Disc, item.TrackCount = 0, counts[disc]
		if discs {
			item.Disc = disc
		}

		items = append(items, item)
	}

	return items
}

// ListQueue returns the queue items that play a list's tracks, such as a playlist's, in list
// order. Each item keeps its own album and names the list as where it was queued from. So the
// list's views mark the list and the entry the current item plays from. A list's tracks come
// from many albums, so no item counts the tracks of its disc.
//
// Parameters:
//   - tracks: the list's tracks.
//   - from: the list, as its source's key and its ref.
//
// Returns:
//   - []Item: one item per track.
func ListQueue(tracks []catalog.Track, from catalog.Origin) []Item {
	items := make([]Item, 0, len(tracks))

	for i := range tracks {
		item := ItemOf(tracks[i])

		item.From = from

		items = append(items, item)
	}

	return items
}
