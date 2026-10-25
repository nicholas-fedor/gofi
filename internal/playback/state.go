// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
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
	// From names the list the item was queued from, such as a playlist, so that list's views can
	// mark the item while it plays. It is the zero Origin for an item queued from anything else.
	From media.Origin
	// Format is how the track's file is encoded, with unknown fields at their zero values.
	Format media.Format
	// Gain is the track's ReplayGain data, with unknown values flagged as such.
	Gain media.Gain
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
	// Queue lists the entries in play order. Snapshots share it until the queue changes, so
	// callers must not modify it.
	Queue []Entry
	// Stream is what the current entry's live stream said about itself when it opened, or the
	// zero Stream when the current entry is not a live stream or its stream has not said.
	Stream Stream
	// Gain is the ReplayGain applied to the entry being heard, or no gain when nothing plays.
	// While the entry opens, it is the gain the entry plays at once it opens.
	Gain AppliedGain
	// Version increases with every published snapshot.
	Version uint64
	// QueueVersion changes whenever the queue's entries or play order do, so that a subscriber
	// can tell the queue is unchanged without comparing it.
	QueueVersion uint64
	// Current is the ID of the entry being heard, or the entry opening while Loading is true, or 0
	// when none.
	Current uint64
	// Position is the elapsed time of the current entry. While the entry opens, it is where the
	// entry was asked to start, or 0 while the entry is to start where its item resumes, such as
	// a podcast episode, which shows once it opens.
	Position time.Duration
	// Duration is the length of the current entry, or 0 when unknown. While the entry opens, it
	// is the length its queue item gives.
	Duration time.Duration
	// Volume is the output gain from 0 to 1.
	Volume float64
	// OutputRate is the rate the audio output runs at, which follows the track being heard when
	// the output follows the tracks' rates.
	OutputRate int
	// Status is the transport status. While the current entry opens, it is what the entry does
	// once it opens: [StatusPlaying] or [StatusPaused].
	Status Status
	// Repeat is the repeat mode.
	Repeat Repeat
	// Shuffle reports whether shuffle mode is on.
	Shuffle bool
	// Reconnecting reports whether the current entry's live stream lost its connection and is
	// being redialed, while it plays silence.
	Reconnecting bool
	// Loading reports whether the current entry is opening, so nothing of it plays yet. A source
	// can take seconds to open an entry, such as a media server waking up or yt-dlp finding a
	// video's stream.
	Loading bool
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

// CurrentItem returns the current entry's item as the queue holds it, with a station's name in
// its title rather than what its stream says is on air.
//
// Returns:
//   - Item: the item, or the zero Item while nothing is current.
//   - bool: whether an entry is current.
func (s *State) CurrentItem() (Item, bool) {
	idx := s.Index()
	if idx < 0 {
		return Item{}, false
	}

	return s.Queue[idx].Item, true
}

// Heard reports whether the current entry is being heard: it plays and has opened. While it
// opens, its status is already [StatusPlaying], yet nothing of it plays.
//
// Returns:
//   - bool: whether the status is [StatusPlaying] and the entry is not loading.
func (s *State) Heard() bool {
	return s.Status == StatusPlaying && !s.Loading
}

// Index returns the queue position of the current entry, or -1 when none.
func (s *State) Index() int {
	return slices.IndexFunc(s.Queue, func(e Entry) bool { return e.ID == s.Current })
}

// Next returns the item of the entry that plays after the current one.
//
// Returns:
//   - Item: the next item, or the zero Item.
//   - bool: whether an entry is current and another one follows it.
func (s *State) Next() (Item, bool) {
	idx := s.Index()
	if idx < 0 || idx+1 >= len(s.Queue) {
		return Item{}, false
	}

	return s.Queue[idx+1].Item, true
}

// NowPlaying returns the current entry's item as a player shows it. A live stream that names
// what is on air shows that as the title, with the station's name in the artist's place.
//
// Returns:
//   - Item: the item, or the zero Item while nothing is current.
//   - bool: whether an entry is current.
func (s *State) NowPlaying() (Item, bool) {
	item, ok := s.CurrentItem()
	if !ok {
		return Item{}, false
	}

	if s.StreamTitle != "" {
		item.Title, item.Artist = s.StreamTitle, item.Title
	}

	return item, true
}

// UpNext returns the entries after the current one, or the whole queue while nothing is current.
//
// Returns:
//   - []Entry: the entries, sharing the queue's backing array, which callers must not modify.
func (s *State) UpNext() []Entry {
	idx := s.Index()
	if idx < 0 {
		return s.Queue
	}

	return s.Queue[idx+1:]
}
