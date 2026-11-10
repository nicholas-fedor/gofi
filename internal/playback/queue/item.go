// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Repeat is the repeat mode.
type Repeat int

// Item is a track as the queue holds it. Its Source and Ref are opaque to playback and
// interpreted by the controller's opener. The rest is display metadata, with the list it was
// queued from and its place on its disc.
type Item struct { // betteralign:ignore // The embedded track comes first, as embeddedstructfieldcheck asks.
	catalog.Track

	// From names the list the item was queued from, such as a playlist, so that list's views can
	// mark the item while it plays. It is the zero Origin for an item queued from anything else.
	From catalog.Origin
	// TrackCount is how many tracks the item's disc holds, which on an album of one disc is the
	// album's track count, or 0 when unknown. The queue works it out from the album the item was
	// queued with, so the track itself does not carry it.
	TrackCount int
}

// Entry is an item in the queue. Its ID is unique for the controller's lifetime, so it stays
// valid when the queue is reordered or items are removed.
type Entry struct {
	Item Item
	ID   uint64
}

// Resumer tells where a queue item resumes when playback starts it without an offset of its
// own, such as a podcast episode the listener stopped partway through. The controller asks it on
// the goroutine that opens the item, never on its own, so it may read a database.
//
//nolint:iface // The controller asks it and the podcasts library answers it, and both reach it here.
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

// unknownName is what a String method returns for a value that names nothing it knows.
const unknownName = "unknown"

// String returns the repeat mode name.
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

// StreamKey names the stream an item plays by its source and ref, so entries that queue the same
// stream share what it says about itself.
//
// Returns:
//   - string: the key.
func (i *Item) StreamKey() string {
	return i.Source + "\x00" + i.Ref
}

// albumKey names the album of an item within its source: its album ref, or else its album
// title, which is all that entries queued without an album ref have.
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
