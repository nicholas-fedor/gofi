// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"math/rand/v2"
	"slices"
)

// queue holds the entries and the play order. It is owned by the controller goroutine.
//
// Entries keep the order they were added in, which is also the order of their IDs. order is the
// play order, a permutation of entry indexes. Turning shuffle on shuffles it, and moving or
// reshuffling entries rearranges it in either mode. Turning shuffle off resets it to the
// identity, the added order.
type queue struct {
	rng     *rand.Rand
	entries []Entry
	order   []int
	// played is the entries in play order, as ordered last built it, or nil once the queue
	// changed. Snapshots share it, so it is replaced, never written to.
	played []Entry
	nextID uint64
	// version changes with every change to the entries or the play order.
	version uint64
	shuffle bool
}

// newQueue returns an empty queue that shuffles with rng.
func newQueue(rng *rand.Rand) *queue {
	return &queue{rng: rng, entries: nil, order: nil, played: nil, nextID: 0, version: 0, shuffle: false}
}

// add appends items and returns their entry IDs.
func (q *queue) add(items []Item) []uint64 {
	q.touch()

	ids := make([]uint64, 0, len(items))

	for i := range items {
		q.nextID++

		q.entries = append(q.entries, Entry{ID: q.nextID, Item: items[i]})
		ids = append(ids, q.nextID)
	}

	// New entries play after everything already queued, in shuffled order when shuffling.
	added := make([]int, 0, len(items))
	for i := range items {
		added = append(added, len(q.entries)-len(items)+i)
	}

	if q.shuffle {
		q.rng.Shuffle(len(added), func(i, j int) { added[i], added[j] = added[j], added[i] })
	}

	q.order = append(q.order, added...)

	return ids
}

// entry returns the entry with id.
func (q *queue) entry(id uint64) (Entry, bool) {
	idx := q.index(id)
	if idx < 0 {
		return Entry{}, false
	}

	return q.entries[idx], true
}

// following returns the ID of the entry that plays after from, or 0 when playback ends.
//
// Params:
//   - from: the entry to advance from, or 0 to start at the beginning.
//   - repeat: the repeat mode.
//   - auto: true when the track ended by itself. Repeat one only applies then.
//
// Returns:
//   - The next entry ID, or 0.
func (q *queue) following(from uint64, repeat Repeat, auto bool) uint64 {
	if len(q.order) == 0 {
		return 0
	}

	pos := q.position(from)

	switch {
	case auto && repeat == RepeatOne && pos >= 0:
		return from
	case pos+1 < len(q.order):
		return q.entries[q.order[pos+1]].ID
	case repeat != RepeatOff:
		return q.entries[q.order[0]].ID
	default:
		return 0
	}
}

// index returns the entries index of id, or -1.
func (q *queue) index(id uint64) int {
	return slices.IndexFunc(q.entries, func(e Entry) bool { return e.ID == id })
}

// keep removes every entry except the one with id, which keeps its ID. When id is not queued,
// such as 0 for no entry, every entry is removed.
func (q *queue) keep(id uint64) {
	q.touch()

	idx := q.index(id)
	if idx < 0 {
		q.entries, q.order = nil, nil

		return
	}

	// Fresh slices let the removed items be collected.
	q.entries, q.order = []Entry{q.entries[idx]}, []int{0}
}

// move moves the entry with id by offset places in the play order, toward the start when
// offset is negative. It stops at either end and reports whether the entry exists.
func (q *queue) move(id uint64, offset int) bool {
	pos := q.position(id)
	if pos < 0 {
		return false
	}

	// Compare rather than add, so that no offset can overflow.
	var target int

	switch last := len(q.order) - 1; {
	case offset > last-pos:
		target = last
	case offset < -pos:
		target = 0
	default:
		target = pos + offset
	}

	idx := q.order[pos]

	q.touch()

	q.order = slices.Insert(slices.Delete(q.order, pos, pos+1), target, idx)

	return true
}

// ordered returns the entries in play order. The slice is built once per change to the queue
// and shared until the next, so callers must not modify it. Its capacity is its length, so an
// append by a caller copies it rather than writing past its end.
func (q *queue) ordered() []Entry {
	if q.played != nil {
		return q.played
	}

	out := make([]Entry, 0, len(q.order))
	for _, i := range q.order {
		out = append(out, q.entries[i])
	}

	q.played = out

	return out
}

// position returns the play order position of id, or -1.
func (q *queue) position(id uint64) int {
	idx := q.index(id)
	if idx < 0 {
		return -1
	}

	return slices.Index(q.order, idx)
}

// preceding returns the ID of the entry that plays before from, or 0 when there is none.
func (q *queue) preceding(from uint64, repeat Repeat) uint64 {
	pos := q.position(from)

	switch {
	case pos > 0:
		return q.entries[q.order[pos-1]].ID
	case pos == 0 && repeat != RepeatOff:
		return q.entries[q.order[len(q.order)-1]].ID
	default:
		return 0
	}
}

// remove deletes the entry with id. It reports whether the entry existed.
func (q *queue) remove(id uint64) bool {
	idx := q.index(id)
	if idx < 0 {
		return false
	}

	q.touch()

	q.entries = slices.Delete(q.entries, idx, idx+1)
	q.order = slices.DeleteFunc(q.order, func(i int) bool { return i == idx })

	for i, e := range q.order {
		if e > idx {
			q.order[i] = e - 1
		}
	}

	return true
}

// removeSource deletes the entries of the source with key, but for the one with keep, in one
// pass. The other entries keep their order and their place in the play order.
//
// Parameters:
//   - key: the source's key.
//   - keep: the entry to leave, or 0 for none.
func (q *queue) removeSource(key string, keep uint64) {
	// moved maps each old entry index to its new one, or -1 for an entry removed.
	moved := make([]int, 0, len(q.entries))
	entries := make([]Entry, 0, len(q.entries))

	for i := range q.entries {
		if q.entries[i].Item.Source == key && q.entries[i].ID != keep {
			moved = append(moved, -1)

			continue
		}

		moved = append(moved, len(entries))
		entries = append(entries, q.entries[i])
	}

	if len(entries) == len(q.entries) {
		return
	}

	order := make([]int, 0, len(entries))

	for _, idx := range q.order {
		if moved[idx] >= 0 {
			order = append(order, moved[idx])
		}
	}

	q.touch()

	q.entries, q.order = entries, order
}

// reorder rebuilds the play order. With shuffle on, current plays first and the rest follow in
// random order.
func (q *queue) reorder(current uint64) {
	q.touch()

	q.order = q.order[:0]
	for i := range q.entries {
		q.order = append(q.order, i)
	}

	if !q.shuffle {
		return
	}

	q.rng.Shuffle(len(q.order), func(i, j int) { q.order[i], q.order[j] = q.order[j], q.order[i] })

	if idx := q.index(current); idx >= 0 {
		pos := slices.Index(q.order, idx)

		q.order[0], q.order[pos] = q.order[pos], q.order[0]
	}
}

// replace sets the queue to items and returns the ID of the entry at start.
func (q *queue) replace(items []Item, start int) uint64 {
	q.touch()

	q.entries = q.entries[:0]
	q.order = q.order[:0]
	q.add(items)

	if start < 0 || start >= len(q.entries) {
		return 0
	}

	id := q.entries[start].ID
	q.reorder(id)

	return id
}

// restore replaces the queue with items in added order and order as the play order. An order
// that is not a permutation of the items is replaced by the added order. It returns the new
// entry IDs, indexed like items.
func (q *queue) restore(items []Item, order []int, shuffle bool) []uint64 {
	q.touch()

	q.entries = q.entries[:0]
	q.order = q.order[:0]
	q.shuffle = false

	ids := q.add(items)

	if isPermutation(order, len(items)) {
		q.order = append(q.order[:0], order...)
	}

	q.shuffle = shuffle

	return ids
}

// setShuffle turns shuffle on or off, keeping current first in the new order. Setting the mode
// the queue already has keeps the play order, so moved or reshuffled entries stay where they
// are.
func (q *queue) setShuffle(on bool, current uint64) {
	was := q.shuffle

	q.shuffle = on

	if q.shuffle != was {
		q.reorder(current)
	}
}

// shuffleAfter shuffles the play order after the entry with id once. That entry and the ones
// before it keep their places, and the shuffle mode is unchanged. When id is not queued, such
// as 0 for no entry, the whole play order is shuffled.
func (q *queue) shuffleAfter(id uint64) {
	q.touch()

	rest := q.order[q.position(id)+1:]

	q.rng.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
}

// touch records a change to the entries or the play order, so the next ordered builds them
// again into a new slice and the queue has a new version.
func (q *queue) touch() {
	q.played = nil
	q.version++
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
