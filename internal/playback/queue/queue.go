// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"math/rand/v2"
	"slices"
)

// Queue holds the entries and the play order. It is owned by the controller goroutine.
//
// Entries keep the order they were added in, which is also the order of their IDs. Order is the
// play order, a permutation of entry indexes. Turning shuffle on shuffles it, and moving or
// reshuffling entries rearranges it in either mode. Turning shuffle off resets it to the
// identity, the added order.
type Queue struct {
	rng     *rand.Rand
	Entries []Entry
	Order   []int
	// played is the entries in play order, as ordered last built it, or nil once the queue
	// changed. Snapshots share it, so it is replaced, never written to.
	played []Entry
	nextID uint64
	// Version changes with every change to the entries or the play order.
	Version uint64
	Shuffle bool
}

// New returns an empty queue that shuffles with rng.
func New(rng *rand.Rand) *Queue {
	return &Queue{rng: rng, Entries: nil, Order: nil, played: nil, nextID: 0, Version: 0, Shuffle: false}
}

// Add appends items and returns their entry IDs.
func (q *Queue) Add(items []Item) []uint64 {
	q.touch()

	ids := make([]uint64, 0, len(items))

	for i := range items {
		q.nextID++

		q.Entries = append(q.Entries, Entry{ID: q.nextID, Item: items[i]})
		ids = append(ids, q.nextID)
	}

	// New entries play after everything already queued, in shuffled order when shuffling.
	added := make([]int, 0, len(items))
	for i := range items {
		added = append(added, len(q.Entries)-len(items)+i)
	}

	if q.Shuffle {
		q.rng.Shuffle(len(added), func(i, j int) { added[i], added[j] = added[j], added[i] })
	}

	q.Order = append(q.Order, added...)

	return ids
}

// BesideAlbum reports whether the entry before or after id in the play order is on the same
// album as id, so that the queue plays the album's tracks in a row.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether a neighbor shares the entry's album, and false for an entry without an
//     album or one that is not queued.
func (q *Queue) BesideAlbum(id uint64) bool {
	pos := q.position(id)
	if pos < 0 {
		return false
	}

	key := albumKey(&q.Entries[q.Order[pos]].Item)
	if key == "" {
		return false
	}

	for _, near := range []int{pos - 1, pos + 1} {
		if near >= 0 && near < len(q.Order) && albumKey(&q.Entries[q.Order[near]].Item) == key {
			return true
		}
	}

	return false
}

// Entry returns the entry with id.
func (q *Queue) Entry(id uint64) (Entry, bool) {
	idx := q.index(id)
	if idx < 0 {
		return Entry{}, false
	}

	return q.Entries[idx], true
}

// Following returns the ID of the entry that plays after from, or 0 when playback ends.
//
// Params:
//   - from: the entry to advance from, or 0 to start at the beginning.
//   - repeat: the repeat mode.
//   - auto: true when the track ended by itself. Repeat one only applies then.
//
// Returns:
//   - The next entry ID, or 0.
func (q *Queue) Following(from uint64, repeat Repeat, auto bool) uint64 {
	if len(q.Order) == 0 {
		return 0
	}

	pos := q.position(from)

	switch {
	case auto && repeat == RepeatOne && pos >= 0:
		return from
	case pos+1 < len(q.Order):
		return q.Entries[q.Order[pos+1]].ID
	case repeat != RepeatOff:
		return q.Entries[q.Order[0]].ID
	default:
		return 0
	}
}

// Keep removes every entry except the one with id, which keeps its ID. When id is not queued,
// such as 0 for no entry, every entry is removed.
func (q *Queue) Keep(id uint64) {
	q.touch()

	idx := q.index(id)
	if idx < 0 {
		q.Entries, q.Order = nil, nil

		return
	}

	// Fresh slices let the removed items be collected.
	q.Entries, q.Order = []Entry{q.Entries[idx]}, []int{0}
}

// Move moves the entry with id by offset places in the play order, toward the start when
// offset is negative. It stops at either end and reports whether the entry exists.
func (q *Queue) Move(id uint64, offset int) bool {
	pos := q.position(id)
	if pos < 0 {
		return false
	}

	// Compare rather than add, so that no offset can overflow.
	var target int

	switch last := len(q.Order) - 1; {
	case offset > last-pos:
		target = last
	case offset < -pos:
		target = 0
	default:
		target = pos + offset
	}

	idx := q.Order[pos]

	q.touch()

	q.Order = slices.Insert(slices.Delete(q.Order, pos, pos+1), target, idx)

	return true
}

// Ordered returns the entries in play order. The slice is built once per change to the queue
// and shared until the next, so callers must not modify it. Its capacity is its length, so an
// append by a caller copies it rather than writing past its end.
func (q *Queue) Ordered() []Entry {
	if q.played != nil {
		return q.played
	}

	out := make([]Entry, 0, len(q.Order))
	for _, i := range q.Order {
		out = append(out, q.Entries[i])
	}

	q.played = out

	return out
}

// Preceding returns the ID of the entry that plays before from, or 0 when there is none.
func (q *Queue) Preceding(from uint64, repeat Repeat) uint64 {
	pos := q.position(from)

	switch {
	case pos > 0:
		return q.Entries[q.Order[pos-1]].ID
	case pos == 0 && repeat != RepeatOff:
		return q.Entries[q.Order[len(q.Order)-1]].ID
	default:
		return 0
	}
}

// Remove deletes the entry with id. It reports whether the entry existed.
func (q *Queue) Remove(id uint64) bool {
	idx := q.index(id)
	if idx < 0 {
		return false
	}

	q.touch()

	q.Entries = slices.Delete(q.Entries, idx, idx+1)
	q.Order = slices.DeleteFunc(q.Order, func(i int) bool { return i == idx })

	for i, e := range q.Order {
		if e > idx {
			q.Order[i] = e - 1
		}
	}

	return true
}

// RemoveSource deletes the entries of the source with key, but for the one with keep, in one
// pass. The other entries keep their order and their place in the play order.
//
// Parameters:
//   - key: the source's key.
//   - keep: the entry to leave, or 0 for none.
func (q *Queue) RemoveSource(key string, keep uint64) {
	// moved maps each old entry index to its new one, or -1 for an entry removed.
	moved := make([]int, 0, len(q.Entries))
	entries := make([]Entry, 0, len(q.Entries))

	for i := range q.Entries {
		if q.Entries[i].Item.Source == key && q.Entries[i].ID != keep {
			moved = append(moved, -1)

			continue
		}

		moved = append(moved, len(entries))
		entries = append(entries, q.Entries[i])
	}

	if len(entries) == len(q.Entries) {
		return
	}

	order := make([]int, 0, len(entries))

	for _, idx := range q.Order {
		if moved[idx] >= 0 {
			order = append(order, moved[idx])
		}
	}

	q.touch()

	q.Entries, q.Order = entries, order
}

// Replace sets the queue to items and returns the ID of the entry at start.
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

// Restore replaces the queue with items in added order and order as the play order. An order
// that is not a permutation of the items is replaced by the added order. It returns the new
// entry IDs, indexed like items.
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

// SetShuffle turns shuffle on or off, keeping current first in the new order. Setting the mode
// the queue already has keeps the play order, so moved or reshuffled entries stay where they
// are.
func (q *Queue) SetShuffle(on bool, current uint64) {
	was := q.Shuffle

	q.Shuffle = on

	if q.Shuffle != was {
		q.reorder(current)
	}
}

// ShuffleAfter shuffles the play order after the entry with id once. That entry and the ones
// before it keep their places, and the shuffle mode is unchanged. When id is not queued, such
// as 0 for no entry, the whole play order is shuffled.
func (q *Queue) ShuffleAfter(id uint64) {
	q.touch()

	rest := q.Order[q.position(id)+1:]

	q.rng.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
}

// index returns the entries index of id, or -1.
func (q *Queue) index(id uint64) int {
	return slices.IndexFunc(q.Entries, func(e Entry) bool { return e.ID == id })
}

// position returns the play order position of id, or -1.
func (q *Queue) position(id uint64) int {
	idx := q.index(id)
	if idx < 0 {
		return -1
	}

	return slices.Index(q.Order, idx)
}

// reorder rebuilds the play order. With shuffle on, current plays first and the rest follow in
// random order.
func (q *Queue) reorder(current uint64) {
	q.touch()

	q.Order = q.Order[:0]
	for i := range q.Entries {
		q.Order = append(q.Order, i)
	}

	if !q.Shuffle {
		return
	}

	q.rng.Shuffle(len(q.Order), func(i, j int) { q.Order[i], q.Order[j] = q.Order[j], q.Order[i] })

	if idx := q.index(current); idx >= 0 {
		pos := slices.Index(q.Order, idx)

		q.Order[0], q.Order[pos] = q.Order[pos], q.Order[0]
	}
}

// touch records a change to the entries or the play order, so the next ordered builds them
// again into a new slice and the queue has a new version.
func (q *Queue) touch() {
	q.played = nil
	q.Version++
}

// isPermutation reports whether order holds each of 0 to count-1 exactly once.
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
