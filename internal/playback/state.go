// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playback owns what is playing: the queue, the transport state, and the audio engine.
//
// A single [Controller] goroutine owns all playback state. Callers change it through the
// controller's methods and observe it through immutable [State] snapshots.
package playback

import (
	"cmp"
	"slices"
	"time"
)

// Status is the transport status.
type Status int

// Transport statuses. StatusStopped is the zero value.
const (
	StatusStopped Status = iota
	StatusPlaying
	StatusPaused
)

// Repeat is the repeat mode.
type Repeat int

// Repeat modes. RepeatOff is the zero value.
const (
	RepeatOff Repeat = iota
	RepeatAll
	RepeatOne
)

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
	// Year is the release year, or 0 when unknown.
	Year int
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
	// Err is the most recent playback error, cleared when a track starts successfully.
	Err error
	// Queue lists the entries in play order. Callers must not modify it.
	Queue []Entry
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
	// Shuffle reports whether play order is shuffled.
	Shuffle bool
}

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

// Saved is the playback state that outlives the process.
type Saved struct {
	// Items are the queue entries in the order they were added.
	Items []Item
	// Order is the play order as indexes into Items.
	Order []int
	// Current is the index in Items of the current entry, or -1 when none.
	Current int
	// Position is the elapsed time of the current entry.
	Position time.Duration
	// Volume is the output gain from 0 to 1.
	Volume float64
	// Repeat is the repeat mode.
	Repeat Repeat
	// Shuffle reports whether play order is shuffled.
	Shuffle bool
}

// Saved returns the part of the snapshot that is restored on the next start.
func (s *State) Saved() Saved {
	added := slices.Clone(s.Queue)
	slices.SortFunc(added, func(a, b Entry) int { return cmp.Compare(a.ID, b.ID) })

	index := make(map[uint64]int, len(added))
	saved := Saved{
		Items:    make([]Item, 0, len(added)),
		Order:    make([]int, 0, len(s.Queue)),
		Current:  -1,
		Position: s.Position,
		Volume:   s.Volume,
		Repeat:   s.Repeat,
		Shuffle:  s.Shuffle,
	}

	for i, e := range added {
		index[e.ID] = i
		saved.Items = append(saved.Items, e.Item)
	}

	for _, e := range s.Queue {
		saved.Order = append(saved.Order, index[e.ID])
	}

	if i, ok := index[s.Current]; ok {
		saved.Current = i
	}

	return saved
}
