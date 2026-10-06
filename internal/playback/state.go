// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playback owns what is playing: the queue, the transport state, and the audio engine.
//
// A single [Controller] goroutine owns all playback state. Callers change it through the
// controller's methods and observe it through immutable [State] snapshots.
package playback

import (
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

// Item is something that can be played. Its fields are opaque to playback and interpreted by
// the [Opener].
type Item struct {
	// Source names the source that can open the item.
	Source string
	// Ref identifies the item within its source.
	Ref string
	// Title is a display name.
	Title string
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
