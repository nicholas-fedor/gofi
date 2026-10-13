// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Pick is which of the queue's items an add takes.
type Pick int

// The picks of an add.
const (
	// PickCurrent takes the item being heard, or the one the queue stopped on.
	PickCurrent Pick = iota + 1
	// PickQueue takes every queued item, in play order.
	PickQueue
)

var (
	// ErrNothingPlaying is returned for [PickCurrent] with no current item.
	ErrNothingPlaying = errors.New("nothing is playing")
	// ErrQueueEmpty is returned for [PickQueue] with nothing queued.
	ErrQueueEmpty = errors.New("the queue is empty")
	// ErrBadPick is returned for a pick other than [PickCurrent] and [PickQueue].
	ErrBadPick = errors.New("add takes the current item or the queue")
)

// Take returns the items of a queue that an add takes.
//
// Parameters:
//   - queue: the queue, as the running gofi's state or the saved queue gives it.
//   - pick: which items to take.
//
// Returns:
//   - []playback.Item: the current item, or every item in play order.
//   - error: [ErrNothingPlaying], [ErrQueueEmpty], or [ErrBadPick].
func Take(queue *playback.Saved, pick Pick) ([]playback.Item, error) {
	switch pick {
	case PickCurrent:
		if queue.Current < 0 || queue.Current >= len(queue.Items) {
			return nil, ErrNothingPlaying
		}

		return []playback.Item{queue.Items[queue.Current]}, nil
	case PickQueue:
		items := make([]playback.Item, 0, len(queue.Order))

		for _, i := range queue.Order {
			if i >= 0 && i < len(queue.Items) {
				items = append(items, queue.Items[i])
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
		return "unknown"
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
