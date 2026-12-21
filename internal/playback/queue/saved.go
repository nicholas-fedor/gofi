// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// Saved is the playback state that gofi stores for its next run.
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
	// Shuffle reports whether shuffle mode is on.
	Shuffle bool
}

// Pick is which of a queue's items a command takes, such as an add to a playlist or a favorite of
// what plays.
type Pick int

// The picks of an add.
const (
	// PickCurrent takes the item being heard, or the one the queue stopped on.
	PickCurrent Pick = iota + 1
	// PickQueue takes every queued item, in play order.
	PickQueue
)

var (
	// ErrQueueEmpty is returned for [PickQueue] with nothing queued, which is the caller's mistake.
	ErrQueueEmpty = refusal.New("the queue is empty")
	// ErrBadPick is returned for a pick other than [PickCurrent] and [PickQueue], which is the
	// caller's mistake.
	ErrBadPick = refusal.New("add takes the current item or the queue")
)

// Take returns the items of the queue that a pick takes.
//
// Parameters:
//   - pick: which items to take.
//
// Returns:
//   - []Item: the current item, or every item in play order.
//   - error: [ErrNothingPlaying], [ErrQueueEmpty], or [ErrBadPick].
func (s *Saved) Take(pick Pick) ([]Item, error) {
	switch pick {
	case PickCurrent:
		if s.Current < 0 || s.Current >= len(s.Items) {
			return nil, ErrNothingPlaying
		}

		return []Item{s.Items[s.Current]}, nil
	case PickQueue:
		items := make([]Item, 0, len(s.Order))

		for _, i := range s.Order {
			if i >= 0 && i < len(s.Items) {
				items = append(items, s.Items[i])
			}
		}

		if len(items) == 0 {
			return nil, ErrQueueEmpty
		}

		return items, nil
	default:
		return nil, ErrBadPick
	}
}

// String names a pick as the IPC protocol sends it.
//
// Returns:
//   - string: current or queue.
func (p Pick) String() string {
	switch p {
	case PickCurrent:
		return "current"
	case PickQueue:
		return "queue"
	default:
		return unknownName
	}
}

// ParsePick returns the pick a name names.
//
// Parameters:
//   - name: current or queue.
//
// Returns:
//   - Pick: the pick.
//   - error: [ErrBadPick] for any other name.
func ParsePick(name string) (Pick, error) {
	for _, pick := range []Pick{PickCurrent, PickQueue} {
		if pick.String() == name {
			return pick, nil
		}
	}

	return 0, ErrBadPick
}
