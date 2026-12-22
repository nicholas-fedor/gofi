// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import "slices"

// Add appends items and returns their entry IDs.
//
// Parameters:
//   - items: the items to append.
//
// Returns:
//   - []uint64: the ID of each new entry, in the order of the items.
func (q *Queue) Add(items []Item) []uint64 {
	ids, added := q.newEntries(items)

	// New entries play after everything already queued, in shuffled order when shuffling.
	if q.Shuffle {
		q.rng.Shuffle(len(added), func(i, j int) { added[i], added[j] = added[j], added[i] })
	}

	q.Order = append(q.Order, added...)

	return ids
}

// AddAfter adds items to play right after an entry, in the order given, with shuffle on or off, and
// returns their entry IDs.
//
// When that entry is not queued, such as 0 for no entry, they play first. Turning shuffle off later
// puts them back in added order, after every entry already queued.
//
// Parameters:
//   - items: the items to add.
//   - id: the entry they play after, or 0 to play first.
//
// Returns:
//   - []uint64: the ID of each new entry, in the order of the items.
func (q *Queue) AddAfter(items []Item, id uint64) []uint64 {
	at := q.position(id) + 1

	ids, added := q.newEntries(items)

	q.Order = slices.Insert(q.Order, at, added...)

	return ids
}

// Replace sets the queue to items and returns the ID of the entry at start.
//
// Parameters:
//   - items: the items of the new queue.
//   - start: the index of the item whose entry plays first.
//
// Returns:
//   - uint64: the entry's ID, or 0 for a start outside the items.
func (q *Queue) Replace(items []Item, start int) uint64 {
	q.touch()

	q.Entries = q.Entries[:0]
	q.Order = q.Order[:0]
	q.Add(items)

	if start < 0 || start >= len(q.Entries) {
		return 0
	}

	id := q.Entries[start].ID
	q.reorder(id)

	return id
}

// Restore replaces the queue with items in added order and order as the play order. An order that
// is not a permutation of the items is replaced by the added order, and the new entry IDs come back
// indexed like items.
//
// Parameters:
//   - items: the items, in the order they were added.
//   - order: the indexes of the items, in play order.
//   - shuffle: whether shuffle is on. The play order is kept either way.
//
// Returns:
//   - []uint64: the ID of each new entry, in the order of the items.
func (q *Queue) Restore(items []Item, order []int, shuffle bool) []uint64 {
	q.touch()

	q.Entries = q.Entries[:0]
	q.Order = q.Order[:0]
	q.Shuffle = false

	ids := q.Add(items)

	if isPermutation(order, len(items)) {
		q.Order = append(q.Order[:0], order...)
	}

	q.Shuffle = shuffle

	return ids
}

// newEntries adds an entry for each item after the entries already queued, and leaves the play
// order to its caller.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []uint64: the new entries' IDs, in the order of items.
//   - []int: the new entries' indexes, in the order of items.
func (q *Queue) newEntries(items []Item) ([]uint64, []int) {
	q.touch()

	ids, added := make([]uint64, 0, len(items)), make([]int, 0, len(items))

	for i := range items {
		q.nextID++

		q.Entries = append(q.Entries, Entry{ID: q.nextID, Item: items[i]})
		ids, added = append(ids, q.nextID), append(added, len(q.Entries)-1)
	}

	return ids, added
}

// isPermutation reports whether the order lists each index from 0 to one below the count
// exactly once.
//
// Parameters:
//   - order: the indexes to check.
//   - count: how many indexes there must be.
//
// Returns:
//   - bool: whether the order is a permutation.
func isPermutation(order []int, count int) bool {
	if len(order) != count {
		return false
	}

	// Sorted, a permutation of 0 to count-1 is exactly the identity.
	for i, idx := range slices.Sorted(slices.Values(order)) {
		if idx != i {
			return false
		}
	}

	return true
}
