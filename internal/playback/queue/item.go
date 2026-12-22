// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Repeat is the repeat mode.
type Repeat int

// Item is a track as the queue stores it. Its Source and Ref are opaque to playback and interpreted
// by the controller's opener. The rest is display metadata, with the list it was queued from and
// its place on its disc.
type Item struct { // betteralign:ignore // The lint rule for embedded fields puts the track first.
	catalog.Track

	// From identifies the list the item was queued from, such as a playlist. That list's views can
	// then mark the item while it plays. It is the zero Origin for an item queued from anything
	// else.
	From catalog.Origin
	// TrackCount is how many tracks the item's disc has, or 0 when unknown, such as for a track
	// alone. On an album of one disc, that is the album's track count. The queue works it out from
	// the album the item was queued with.
	TrackCount int
}

// Entry is an item in the queue, with an ID unique for the controller's lifetime. Reordering the
// queue or removing other items does not change it.
type Entry struct {
	Item Item
	ID   uint64
}

// Resumer reports where a queue item resumes when playback starts it without an offset of its own,
// such as a podcast episode the listener stopped partway through.
//
// The controller calls it on the goroutine that opens the item and never on its own goroutine,
// which lets it read a database.
//
//nolint:iface // The controller's opens ask it and the podcasts library answers it, and both import queue.
type Resumer interface {
	// ResumeAt returns where item resumes, and whether it resumes at all. An item that does not
	// resume plays from its start.
	ResumeAt(ctx context.Context, item *Item) (time.Duration, bool)
}

// Repeat modes. RepeatOff is the zero value.
const (
	RepeatOff Repeat = iota
	RepeatAll
	RepeatOne
)

// unknownName is what a String method returns for a value that is none of its type's constants.
const unknownName = "unknown"

// String returns the repeat mode name.
//
// Returns:
//   - string: off, all, or one, or unknown for any other mode.
func (r Repeat) String() string {
	switch r {
	case RepeatOff:
		return "off"
	case RepeatAll:
		return "all"
	case RepeatOne:
		return "one"
	default:
		return unknownName
	}
}

// ItemOf returns the queue item that plays a track, which has:
//   - the source key and the ref for the source registry to open.
//   - the album's ref that its cover art is fetched by.
//   - the ReplayGain data the player applies.
//   - the title, artist, album, format, year, track number, and length the player shows.
//
// The item has its disc number only when that is past 1, which shows the album has several discs.
// The disc's track count is 0 for unknown, since working it out takes the whole album. The item's
// genre is empty, since the queue uses none.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - Item: the item.
func ItemOf(track catalog.Track) Item {
	if track.Disc <= 1 {
		track.Disc = 0
	}

	track.Genre = ""

	return Item{Track: track, From: catalog.Origin{Source: "", Ref: ""}, TrackCount: 0}
}

// IsFrom reports whether the item was queued from a list, such as a playlist, which the list's
// views mark while it plays. An item queued from no list is from none.
//
// Parameters:
//   - origin: the list, as its source's key and its ref.
//
// Returns:
//   - bool: whether the item was queued from the list.
func (i *Item) IsFrom(origin catalog.Origin) bool {
	return i.From.Ref != "" && i.From == origin
}

// IsOfAlbum reports whether the item comes from an album, by the album's source, title, and artist.
// An album two sources have contains the item only in the source it plays from.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether the item plays from the album.
func (i *Item) IsOfAlbum(album *catalog.Album) bool {
	return i.Source == album.Source && i.Album == album.Title && i.Artist == album.Artist
}

// IsTrack reports whether the item is a track, which has the same ref from the same source. A track
// two sources have is the item only in the source it plays from, and the zero item is no track.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether the item plays the track.
func (i *Item) IsTrack(track *catalog.Track) bool {
	return i.Ref != "" && i.Source == track.Source && i.Ref == track.Ref
}

// StreamKey names the stream an item plays by its source and ref, so entries that queue the same
// stream share what it says about itself.
//
// Returns:
//   - string: the key.
func (i *Item) StreamKey() string {
	return i.Source + "\x00" + i.Ref
}

// From returns the queue that plays a list from one of its rows.
//
// The queue has the items of the rows that can play, in order. From also returns the index among
// them of the row to play from. When that row cannot play, the index is that of the first row after
// it that can play.
//
// Parameters:
//   - count: how many rows the list has.
//   - item: the queue item of the row at a place, and whether it can play.
//   - from: the row to play from.
//
// Returns:
//   - []Item: the items that can play.
//   - int: the index of the item to play first, or the number of items when neither the row to play
//     from nor any row after it can play.
func From(count int, item func(at int) (Item, bool), from int) ([]Item, int) {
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

// Of returns the queue items that play an album's tracks, in album order. Each item has its track
// number and how many tracks its disc has, for the Now playing view. On an album of several discs,
// it also has its disc.
//
// The album detail numbers such a track 2-3, and the item counts discs from 1 as the detail does.
//
// A disc's count is the larger of the tracks listed on it and the highest number on it. That way a
// disc whose listing leaves out a track the source cannot open never counts fewer tracks than its
// last number.
//
// Parameters:
//   - tracks: the album's tracks, in disc and track order.
//
// Returns:
//   - []Item: one item per track.
func Of(tracks []catalog.Track) []Item {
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

// OfList returns the queue items that play a list's tracks, such as a playlist's, in list order.
//
// Each item has its track's album and records the list as where it was queued from. The list's
// views use that to mark the list and the entry the current item plays from. A list's tracks come
// from many albums, so no item counts the tracks of its disc.
//
// Parameters:
//   - tracks: the list's tracks.
//   - from: the list, as its source's key and its ref.
//
// Returns:
//   - []Item: one item per track.
func OfList(tracks []catalog.Track, from catalog.Origin) []Item {
	items := make([]Item, 0, len(tracks))

	for i := range tracks {
		item := ItemOf(tracks[i])

		item.From = from

		items = append(items, item)
	}

	return items
}

// albumKey names the album of an item within its source by its album ref, or else by its album
// title. The title is all that entries queued without an album ref have.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - string: the key, or "" for an item without an album.
func albumKey(item *Item) string {
	switch {
	case item.AlbumRef != "":
		return item.Source + "\x00ref\x00" + item.AlbumRef
	case item.Album != "":
		return item.Source + "\x00title\x00" + item.Album
	default:
		return ""
	}
}
