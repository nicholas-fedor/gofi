// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"slices"
	"time"
)

// Status is the transport status.
type Status int

// Repeat is the repeat mode.
type Repeat int

// Item is something that can be played. Source and Ref are opaque to playback and interpreted
// by the [Opener]. The rest is display metadata.
type Item struct {
	// Source names the source that can open the item.
	Source string
	// Ref identifies the item within its source.
	Ref string
	// Title is a display name.
	Title string
	// Artist is the track artist, or "" when unknown.
	Artist string
	// Album is the album name, or "" when unknown.
	Album string
	// AlbumRef identifies the item's album within its source, as the source's album listing
	// names it, so its cover art can be fetched, or "" when unknown. It is opaque and never
	// carries credentials.
	AlbumRef string
	// Format is how the track's file is encoded, with unknown fields at their zero values.
	Format Format
	// Gain is the track's ReplayGain data, with unknown values flagged as such.
	Gain Gain
	// Year is the release year, or 0 when unknown.
	Year int
	// Disc is the item's disc on an album of several discs, or 0 on an album of one disc and
	// when unknown.
	Disc int
	// Number is the item's track number on its disc, or 0 when unknown.
	Number int
	// TrackCount is how many tracks the item's disc holds, which on an album of one disc is the
	// album's track count, or 0 when unknown.
	TrackCount int
	// Duration is the track length, or 0 when unknown.
	Duration time.Duration
}

// Entry is an item in the queue. Its ID is unique for the controller's lifetime, so it stays
// valid when the queue is reordered or items are removed.
type Entry struct {
	Item Item
	ID   uint64
}

// State is an immutable snapshot of playback.
type State struct {
	// Err is why playback fell short since the current entry changed last: the entries that
	// failed to open on the way to it, a stream that failed while it played, or why nothing
	// opened. A [*PlayError] names each entry that failed. Err clears whenever the current entry
	// changes, unless the change itself skipped a failure.
	Err error
	// StreamTitle is what a live stream, such as a radio station, says is on air now, or "".
	StreamTitle string
	// Queue lists the entries in play order. Callers must not modify it.
	Queue []Entry
	// Stream is what the current entry's live stream said about itself when it opened, or the
	// zero Stream when the current entry is not a live stream or its stream has not said.
	Stream Stream
	// Gain is the ReplayGain applied to the entry being heard, or no gain when nothing plays.
	Gain AppliedGain
	// Version increases with every published snapshot.
	Version uint64
	// Current is the ID of the entry being heard, or 0 when none.
	Current uint64
	// Position is the elapsed time of the current entry.
	Position time.Duration
	// Duration is the length of the current entry, or 0 when unknown.
	Duration time.Duration
	// Volume is the output gain from 0 to 1.
	Volume float64
	// Status is the transport status.
	Status Status
	// Repeat is the repeat mode.
	Repeat Repeat
	// Shuffle reports whether shuffle mode is on.
	Shuffle bool
	// Reconnecting reports whether the current entry's live stream lost its connection and is
	// being redialed, while it plays silence.
	Reconnecting bool
}

// Transport statuses. StatusStopped is the zero value.
const (
	StatusStopped Status = iota
	StatusPlaying
	StatusPaused
)

// Repeat modes. RepeatOff is the zero value.
const (
	RepeatOff Repeat = iota
	RepeatAll
	RepeatOne
)

// String returns the status name.
func (s Status) String() string {
	switch s {
	case StatusStopped:
		return "stopped"
	case StatusPlaying:
		return "playing"
	case StatusPaused:
		return "paused"
	default:
		return "unknown"
	}
}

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
		return "unknown"
	}
}

// Index returns the queue position of the current entry, or -1 when none.
func (s *State) Index() int {
	return slices.IndexFunc(s.Queue, func(e Entry) bool { return e.ID == s.Current })
}
