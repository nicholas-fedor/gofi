// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"
)

// WriteQueue orders the writes of each setting, so they reach the store one at a time and in the
// order they were made.
//
// A change made while a write of its setting is in flight waits for it, in place of any change that
// waited before it. The store then ends on the last change.
//
// It holds no lock, so only one goroutine may use it.
type WriteQueue struct {
	// writes holds the settings with a write in flight, by key.
	writes map[string]*queuedWrite
}

// queuedWrite is the write of a setting in flight, and the change that waits for it.
type queuedWrite struct {
	// next is the value of the change that waits.
	next []string
	// waiting reports whether a change waits.
	waiting bool
}

// NewWriteQueue returns a queue with no write in flight.
//
// Returns:
//   - *WriteQueue: the queue.
func NewWriteQueue() *WriteQueue {
	return &WriteQueue{writes: map[string]*queuedWrite{}}
}

// Busy reports whether a write of a setting is in flight.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - bool: whether a write is in flight.
func (q *WriteQueue) Busy(key string) bool {
	_, busy := q.writes[key]

	return busy
}

// Done takes in the end of a write of a setting. The change that waited for it goes next, and stays
// in flight. With none waiting, the setting has no write in flight.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - []string: the value of the change that waited, or nil.
//   - bool: whether a change waited, which goes to the store now.
func (q *WriteQueue) Done(key string) ([]string, bool) {
	if queued, busy := q.writes[key]; busy && queued.waiting {
		next := queued.next

		queued.next, queued.waiting = nil, false

		return next, true
	}

	delete(q.writes, key)

	return nil, false
}

// Start begins a write of a setting. With none of its writes in flight, the write goes now.
// Otherwise the change waits for the write in flight, in place of any change that waited before.
//
// Parameters:
//   - key: the setting.
//   - args: the new value.
//
// Returns:
//   - bool: whether the write goes to the store now.
func (q *WriteQueue) Start(key string, args []string) bool {
	if queued, busy := q.writes[key]; busy {
		queued.next, queued.waiting = slices.Clone(args), true

		return false
	}

	q.writes[key] = &queuedWrite{next: nil, waiting: false}

	return true
}
